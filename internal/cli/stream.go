package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// maxLine is the longest line of standard input sent as one message.
const maxLine = 1 << 20

var errLineTooLong = errors.New("line too long")

// tally counts a stream's messages by direction.
type tally map[core.Direction]int

// runStream opens a stream of the request's method, of the given kind,
// sends standard input to it unless the method is server-streaming, and
// prints what comes back. Events are read here; standard input is read on
// another goroutine, which Execute never waits for.
func (a *app) runStream(e *engine.Engine, o engine.SendOptions, kind rpc.MethodKind, output string) error {
	rep := &lineReporter{w: a.d.Stderr}
	p, sess, err := e.OpenStream(a.ctx, o)
	if err != nil {
		res := core.Result{Kind: core.KindGRPC, Err: err.Error(), Reason: core.ReasonOf(err)}
		a.record(e, o, p, res, nil)
		return a.endStream(output, explained(res, p), &engine.Window{}, tally{}, rep.stop())
	}
	if kind != rpc.ServerStream {
		a.announceTerminal(sess)
		go a.feed(sess, rep)
	}
	var w engine.Window
	n := tally{}
	var done core.Result
	keep := output == "json" || !o.NoHistory
	for ev := range sess.Events() {
		if ev.Done != nil {
			done = *ev.Done
			continue
		}
		a.show(output, *ev.Message, &w, keep)
		n[ev.Message.Direction]++
	}
	rejected := rep.stop()
	a.record(e, o, p, done, w.Messages())
	return a.endStream(output, explained(done, p), &w, n, rejected)
}

// announceTerminal says, once, that the stream's messages are read from the
// terminal, when standard input is one: otherwise pigeon would seem to
// hang. It says so only for a stream that reached its server, which is
// known as soon as the stream is opened: one that did not has nothing to
// read messages for, and its end says why. A pipe or a file is read
// without a word.
func (a *app) announceTerminal(sess engine.Session) {
	if sess.Opened() && a.d.StdinIsTerminal != nil && a.d.StdinIsTerminal() {
		fmt.Fprintln(a.d.Stderr, "pigeon: reading messages from the terminal, one JSON object per line; ctrl+d to finish")
	}
}

// show keeps a message in w when keep is set, and prints a received one as
// one compact line as it arrives, except in json mode, which prints at the
// end.
func (a *app) show(output string, m core.StreamMessage, w *engine.Window, keep bool) {
	if keep {
		w.Add(m)
	}
	if output == "json" || m.Direction != core.DirectionReceived {
		return
	}
	var b bytes.Buffer
	_ = json.Compact(&b, []byte(m.JSON)) // rpc only renders valid JSON
	b.WriteByte('\n')
	_, _ = a.d.Stdout.Write(b.Bytes())
}

// endStream prints how the stream ended and returns the exit status. An
// input line that was rejected turns a success into a usage failure.
func (a *app) endStream(output string, res core.Result, w *engine.Window, n tally, rejected int) error {
	code := exitFor(res.Outcome())
	if code == ExitOK && rejected > 0 {
		code = ExitUsage
	}
	switch {
	case output == "json":
		if err := writeStreamJSON(a, res, w); err != nil {
			return err
		}
	case res.Err != "":
		return &codeError{code: code, err: errors.New(res.Err)}
	case output == "full":
		fmt.Fprintf(a.d.Stderr, "gRPC %s\n%s  sent %d  received %d\n", statusText(res.GRPC),
			core.FormatDuration(res.Duration), n[core.DirectionSent], n[core.DirectionReceived])
	case res.GRPC.Code != "OK":
		return &codeError{code: code, err: errors.New(statusText(res.GRPC))}
	}
	return exitError(code)
}

// writeStreamJSON prints the json object of a stream: that of a unary call
// with the window's messages and, after them, how many were dropped.
func writeStreamJSON(a *app, res core.Result, w *engine.Window) error {
	out := newJSONGRPCResult(res)
	out.Messages = jsonMessages(w.Messages())
	dropped := w.Dropped()
	out.Dropped = &dropped
	return encodeJSON(a, out)
}

// feed sends each non-empty line of standard input, trimmed, as one
// message and closes the sending side at the end of input. It stops early
// when the stream has ended.
func (a *app) feed(sess engine.Session, rep *lineReporter) {
	if a.d.feedDone != nil {
		defer a.d.feedDone()
	}
	in := a.d.Stdin
	if in == nil {
		in = strings.NewReader("")
	}
	r := bufio.NewReader(in)
	for n := 1; ; n++ {
		line, tooLong, err := readLine(r)
		if !sendLine(sess, n, line, tooLong, rep) {
			return
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				rep.reject("read standard input: %v", err)
			}
			_ = sess.CloseSend()
			return
		}
	}
}

// readLine reads one line without its end. A line longer than maxLine is
// read to its end but not kept, and tooLong is set. err is the read error,
// io.EOF at the end of input.
func readLine(r *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		chunk, more, err := r.ReadLine()
		if !tooLong && len(line)+len(chunk) > maxLine {
			tooLong, line = true, nil
		}
		if !tooLong {
			line = append(line, chunk...)
		}
		if !more || err != nil {
			return line, tooLong, err
		}
	}
}

// sendLine sends line n unless it is blank. A line that cannot be sent is
// reported without any of its content. It returns false once the stream has ended.
func sendLine(sess engine.Session, n int, line []byte, tooLong bool, rep *lineReporter) bool {
	if tooLong {
		rep.reject("%s", rejection(n, errLineTooLong))
		return true
	}
	text := strings.TrimSpace(string(line))
	if text == "" {
		return true
	}
	err := sess.Send(text)
	closed := errors.Is(err, rpc.ErrStreamClosed)
	if err != nil && !closed {
		rep.reject("%s", rejection(n, err))
	}
	return !closed
}

// rejection says why line n was not sent. An invalid message is reported
// by position only: the parser's own text can quote the line.
func rejection(n int, err error) string {
	var me *rpc.MessageError
	if !errors.As(err, &me) {
		return fmt.Sprintf("line %d: %v", n, err)
	}
	if me.Column > 0 {
		return fmt.Sprintf("line %d: invalid message at column %d", n, me.Column)
	}
	return fmt.Sprintf("line %d: invalid message", n)
}

// lineReporter reports rejected input on standard error from the input
// goroutine until the stream has ended, and counts the reports.
type lineReporter struct {
	mu       sync.Mutex
	w        io.Writer
	stopped  bool
	rejected int
}

func (r *lineReporter) reject(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return
	}
	r.rejected++
	fmt.Fprintf(r.w, "pigeon: "+format+"\n", args...)
}

// stop ends reporting, so nothing more is written, and returns the count.
func (r *lineReporter) stop() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
	return r.rejected
}
