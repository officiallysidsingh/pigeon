package core

import (
	"fmt"
	"strings"
	"time"
)

// CheckState says how a check ended.
type CheckState string

// The states. A check is not checked when the call did not complete.
const (
	CheckPassed     CheckState = "passed"
	CheckFailed     CheckState = "failed"
	CheckNotChecked CheckState = "not_checked"
)

// CheckResult is how one check ended. Check, Want and Got may hold a secret
// of the request or of the response until they are masked.
type CheckResult struct {
	Check Check      `json:"check"`
	State CheckState `json:"state"`
	// Want is the value expected, as JSON, when the check failed because
	// that is of another type than the one found.
	Want string `json:"want,omitempty"`
	// Got is what was found, on one line: a value as JSON, so a text is in
	// quotes, a time or a size in its unit, a gRPC status as it is, and for
	// the conditions length and type the length and the type.
	Got string `json:"got,omitempty"`
	// Reason is why the check failed when Got does not say it. It repeats
	// no value of the response.
	Reason string `json:"reason,omitempty"`
	// Message is the number, from 1, of the message a check of every or
	// any message failed on; for any, that is the last.
	Message int `json:"message,omitempty"`
}

// Evaluate is res, the response of the request r as Resolve returned it,
// with its Checks and Captures filled in from the messages res holds. A long
// stream holds only its newest: for one, use an Evaluator.
func Evaluate(r Request, res Result) Result {
	e := NewEvaluator(r)
	if res.GRPC != nil {
		for _, m := range res.GRPC.Messages {
			if m.Direction == DirectionReceived {
				e.Message(m.JSON)
			}
		}
	}
	return e.Finish(res)
}

// Evaluator checks a response, and takes the values to capture from it,
// while its messages arrive one at a time. It keeps
// the answers so far and not the messages. It is for one goroutine at a
// time.
type Evaluator struct {
	checks   []progress
	captures []capturing
	messages int
	last     string
}

// progress is a check and, for one about messages, its answer so far.
type progress struct {
	judge
	result  CheckResult
	decided bool // no later message changes the answer
}

// NewEvaluator returns an Evaluator of the checks and captures of r that are
// on. r is
// the request as Resolve returned it.
func NewEvaluator(r Request) *Evaluator {
	e := &Evaluator{}
	for _, c := range r.Expect {
		if c.Enabled {
			j := newJudge(c, r.Kind)
			e.checks = append(e.checks, progress{judge: j, decided: j.problem != ""})
		}
	}
	for _, c := range r.Capture {
		if c.Enabled {
			e.captures = append(e.captures, newCapturing(c, r.Kind))
		}
	}
	return e
}

// Message takes the next message received, as JSON.
func (e *Evaluator) Message(text string) {
	e.messages++
	e.last = text
	doc := document{text: text, name: "message"}
	for i := range e.checks {
		if p := &e.checks[i]; p.Subject == SubjectMessage && p.Which != WhichLast && !p.decided {
			p.message(&doc, e.messages)
		}
	}
	for i := range e.captures {
		if c := &e.captures[i]; e.messages == 1 && c.From == SubjectMessage && c.look.problem == "" {
			c.first = doc.at(c.look.path)
		}
	}
}

// message gives p message number n.
func (p *progress) message(doc *document, n int) {
	p.result = p.check(doc.at(p.path))
	pass := p.result.State == CheckPassed
	switch p.Which {
	case WhichAny:
		p.decided = pass
	case WhichEvery:
		p.decided = !pass
		if !pass {
			p.result.Message = n
		}
	default:
		p.decided = true
	}
}

// check is the result of j for what was found.
func (j *judge) check(f found) CheckResult {
	a := j.verdict(f)
	r := CheckResult{Check: j.Check, State: CheckFailed, Want: a.want, Got: a.got, Reason: a.reason}
	if a.pass {
		r.State = CheckPassed
	}
	if f.ok && j.problem == "" && a.got == "" {
		r.Got = f.show(a.pass)
	}
	return r
}

// Finish takes the response, whole, and returns it with a result for each
// check and capture that is on, in their order.
func (e *Evaluator) Finish(res Result) Result {
	res.Checks, res.Captures = nil, nil
	body := document{name: "body"}
	if res.REST != nil {
		body.text = string(res.REST.Body)
	}
	for i := range e.checks {
		p := &e.checks[i]
		r := CheckResult{Check: p.Check, State: CheckNotChecked}
		if res.Err == "" {
			r = e.finishCheck(p, res, &body)
		}
		res.Checks = append(res.Checks, r)
	}
	for i := range e.captures {
		c := &e.captures[i]
		r := CaptureResult{Capture: c.Capture, State: CheckNotChecked}
		if res.Err == "" {
			r = c.result(e.finishCapture(c, res, &body))
		}
		res.Captures = append(res.Captures, r)
	}
	return res
}

func (e *Evaluator) finishCheck(p *progress, res Result, body *document) CheckResult {
	switch {
	case p.problem != "":
		return p.check(found{})
	case p.Subject == SubjectMessage:
		return e.finishMessage(p)
	}
	return p.checkAny(e.find(&p.judge, res, body))
}

// finishCapture is what c found in the end. Of a header sent several times
// it is the first.
func (e *Evaluator) finishCapture(c *capturing, res Result, body *document) found {
	switch {
	case c.look.problem != "":
		return found{}
	case c.From != SubjectMessage:
		return e.find(&c.look, res, body)[0]
	case e.messages == 0:
		return found{problem: "no message received"}
	case c.Which == WhichLast:
		return e.lastMessage().at(c.look.path)
	}
	return c.first
}

// lastMessage is the newest message, to be read once more.
func (e *Evaluator) lastMessage() *document { return &document{text: e.last, name: "message"} }

// finishMessage is the answer of a check about messages, all of them seen.
func (e *Evaluator) finishMessage(p *progress) CheckResult {
	switch {
	case e.messages == 0 && (p.Condition != CondNotExists || p.Which == WhichEvery):
		return p.check(found{problem: "no message received"})
	case e.messages == 0:
		return p.check(found{})
	case p.Which == WhichLast:
		return p.check(e.lastMessage().at(p.path))
	case p.Which == WhichAny && !p.decided:
		p.result.Message = e.messages
	}
	return p.result
}

// checkAny is the result for the first of fs that passes, or else for the
// first: a header may have been sent several times.
func (j *judge) checkAny(fs []found) CheckResult {
	first := j.check(fs[0])
	for _, f := range fs[1:] {
		if r := j.check(f); r.State == CheckPassed {
			return r
		}
	}
	return first
}

// find is what the subject of j is in res: one thing or more.
func (e *Evaluator) find(j *judge, res Result, body *document) []found {
	switch {
	case j.Subject == SubjectDuration:
		return []found{{value: wholeNumber(int64(res.Duration)), ok: true, text: FormatDuration(res.Duration),
			exact: res.Duration.Round(time.Microsecond).String()}}
	case j.Subject == SubjectMessages:
		return []found{{value: wholeNumber(int64(e.messages)), ok: true}}
	case res.REST != nil:
		return findREST(j, res.REST, body)
	case res.GRPC != nil:
		return findGRPC(j, res.GRPC)
	}
	return []found{{problem: "no response"}}
}

func findREST(j *judge, r *RESTResult, body *document) []found {
	switch {
	case j.Subject == SubjectStatus:
		return []found{{value: wholeNumber(int64(r.Status)), ok: true}}
	case j.Subject == SubjectHeader:
		return named(r.Headers, j.Where)
	case j.Subject == SubjectSize:
		return []found{{value: wholeNumber(r.Size), ok: true, text: FormatSize(r.Size), exact: fmt.Sprintf("%d B", r.Size)}}
	case r.Truncated:
		return []found{{problem: "body too large to check"}}
	case j.Where == "":
		return []found{{value: body.text, ok: body.text != ""}}
	}
	return []found{body.at(j.path)}
}

func findGRPC(j *judge, g *GRPCResult) []found {
	switch j.Subject {
	case SubjectStatus:
		return []found{{value: g.Code, ok: true, text: g.Code}}
	case SubjectHeader:
		return named(g.Headers, j.Where)
	}
	return named(g.Trailers, j.Where)
}

// named are the values pairs hold under name, in any case, or nothing.
func named(pairs []Pair, name string) []found {
	var out []found
	for _, p := range pairs {
		if strings.EqualFold(p.Name, name) {
			out = append(out, found{value: p.Value, ok: true})
		}
	}
	if out == nil {
		return []found{{}}
	}
	return out
}

// document is a JSON text of the response, read when it is first needed.
type document struct {
	text string
	name string // what a problem calls it
	read bool
	doc  any
	err  error
	deep bool // see placesOf
}

// at is what path leads to in the document.
func (d *document) at(path jsonPath) found {
	if !d.read {
		d.read = true
		d.doc, d.err = decodeJSON([]byte(d.text))
		d.deep = placesOf(d.doc, 1) > maxPlaces
	}
	switch {
	case d.err != nil:
		return found{problem: "the " + d.name + " is not JSON"}
	case d.deep && !path.single():
		return found{problem: "the " + d.name + " is nested too deeply for this path"}
	}
	v, ok := path.find(d.doc)
	return found{value: v, ok: ok}
}
