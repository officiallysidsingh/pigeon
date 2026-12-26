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

// CheckResult is how one check ended. Got is what was found, when there was
// something: a text of the response as it is, a time or a size in its unit,
// and a value at a JSON path as JSON. Reason is why the check failed. Both
// may hold a secret of the response or of the request.
type CheckResult struct {
	Check  Check      `json:"check"`
	State  CheckState `json:"state"`
	Got    string     `json:"got,omitempty"`
	Reason string     `json:"reason,omitempty"`
}

// Evaluate checks the response res of the request r, as Resolve returned
// it, with the messages res holds. A long stream holds only its newest: for
// one, use an Evaluator.
func Evaluate(r Request, res Result) []CheckResult {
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

// Evaluator checks a response whose messages arrive one at a time. It keeps
// the answers so far and not the messages. It is for one goroutine at a
// time.
type Evaluator struct {
	checks   []progress
	messages int
	last     string
}

// progress is a check and, for one about messages, its answer so far.
type progress struct {
	judge
	result  CheckResult
	decided bool // no later message changes the answer
}

// NewEvaluator returns an Evaluator of the checks of r that are on. r is
// the request as Resolve returned it.
func NewEvaluator(r Request) *Evaluator {
	e := &Evaluator{}
	for _, c := range r.Expect {
		if c.Enabled {
			j := newJudge(c, r.Kind)
			e.checks = append(e.checks, progress{judge: j, decided: j.problem != ""})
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
			p.result.Reason = fmt.Sprintf("message %d: %s", n, p.result.Reason)
		}
	default:
		p.decided = true
	}
}

// check is the result of j for what was found.
func (j *judge) check(f found) CheckResult {
	pass, reason := j.verdict(f)
	r := CheckResult{Check: j.Check, State: CheckFailed, Reason: reason}
	if pass {
		r.State = CheckPassed
	}
	if f.ok && j.problem == "" {
		r.Got = f.text
		if r.Got == "" {
			r.Got = compactJSON(f.value)
		}
	}
	return r
}

// Finish takes the response, whole, and returns a result for each check
// that is on, in their order.
func (e *Evaluator) Finish(res Result) []CheckResult {
	var out []CheckResult
	body := document{name: "body"}
	if res.REST != nil {
		body.text = string(res.REST.Body)
	}
	for i := range e.checks {
		p := &e.checks[i]
		switch {
		case res.Err != "":
			out = append(out, CheckResult{Check: p.Check, State: CheckNotChecked})
		case p.problem != "":
			out = append(out, p.check(found{}))
		case p.Subject == SubjectMessage:
			out = append(out, e.finishMessage(p))
		default:
			out = append(out, p.checkAny(e.find(p, res, &body)))
		}
	}
	return out
}

// finishMessage is the answer of a check about messages, all of them seen.
func (e *Evaluator) finishMessage(p *progress) CheckResult {
	switch {
	case e.messages == 0 && (p.Condition != CondNotExists || p.Which == WhichEvery):
		return p.check(found{problem: "no message received"})
	case e.messages == 0:
		return p.check(found{})
	case p.Which == WhichLast:
		return p.check((&document{text: e.last, name: "message"}).at(p.path))
	case p.Which == WhichAny && !p.decided:
		p.result.Reason = "no message passes; in the last, " + p.result.Reason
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

// find is what the subject of p is in res: one thing or more.
func (e *Evaluator) find(p *progress, res Result, body *document) []found {
	switch {
	case p.Subject == SubjectDuration:
		return []found{{value: wholeNumber(int64(res.Duration)), ok: true, text: FormatDuration(res.Duration),
			exact: res.Duration.Round(time.Microsecond).String()}}
	case p.Subject == SubjectMessages:
		return []found{{value: wholeNumber(int64(e.messages)), ok: true}}
	case res.REST != nil:
		return findREST(p, res.REST, body)
	case res.GRPC != nil:
		return findGRPC(p, res.GRPC)
	}
	return []found{{problem: "no response"}}
}

func findREST(p *progress, r *RESTResult, body *document) []found {
	switch {
	case p.Subject == SubjectStatus:
		return []found{{value: wholeNumber(int64(r.Status)), ok: true}}
	case p.Subject == SubjectHeader:
		return named(r.Headers, p.Where)
	case p.Subject == SubjectSize:
		return []found{{value: wholeNumber(r.Size), ok: true, text: FormatSize(r.Size), exact: fmt.Sprintf("%d B", r.Size)}}
	case r.Truncated:
		return []found{{problem: "body too large to check"}}
	case p.Where == "":
		return []found{{value: body.text, ok: body.text != "", text: body.text}}
	}
	return []found{body.at(p.path)}
}

func findGRPC(p *progress, g *GRPCResult) []found {
	switch p.Subject {
	case SubjectStatus:
		return []found{{value: g.Code, ok: true, text: g.Code}}
	case SubjectHeader:
		return named(g.Headers, p.Where)
	}
	return named(g.Trailers, p.Where)
}

// named are the values pairs hold under name, in any case, or nothing.
func named(pairs []Pair, name string) []found {
	var out []found
	for _, p := range pairs {
		if strings.EqualFold(p.Name, name) {
			out = append(out, found{value: p.Value, ok: true, text: p.Value})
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
