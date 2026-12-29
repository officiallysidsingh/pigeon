package cli

import (
	"encoding/xml"
	"fmt"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/engine"
)

// The elements of a JUnit report, as CI systems read them.
type (
	junitSuites struct {
		XMLName xml.Name `xml:"testsuites"`
		Name    string   `xml:"name,attr"`
		junitCounts
		Suites []junitSuite `xml:"testsuite"`
	}
	junitSuite struct {
		Name string `xml:"name,attr"`
		junitCounts
		Timestamp  string           `xml:"timestamp,attr,omitempty"`
		Properties *junitProperties `xml:"properties"`
		Cases      []junitCase      `xml:"testcase"`
	}
	junitCounts struct {
		Tests    int          `xml:"tests,attr"`
		Failures int          `xml:"failures,attr"`
		Errors   int          `xml:"errors,attr"`
		Skipped  int          `xml:"skipped,attr"`
		Time     junitSeconds `xml:"time,attr"`
	}
	junitProperties struct {
		Properties []junitProperty `xml:"property"`
	}
	junitProperty struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	}
	junitCase struct {
		Name    string       `xml:"name,attr"`
		Class   string       `xml:"classname,attr"`
		Time    junitSeconds `xml:"time,attr"`
		Failure *junitReason `xml:"failure"`
		Error   *junitReason `xml:"error"`
		Skipped *junitReason `xml:"skipped"`
	}
	junitReason struct {
		Message string `xml:"message,attr"`
		Text    string `xml:",chardata"`
	}
)

// junitSeconds is a time as a JUnit report has it: in seconds.
type junitSeconds time.Duration

// MarshalText writes the time with three decimals.
func (s junitSeconds) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "%.3f", time.Duration(s).Seconds()), nil
}

// add counts what o counts.
func (c *junitCounts) add(o junitCounts) {
	c.Tests += o.Tests
	c.Failures += o.Failures
	c.Errors += o.Errors
	c.Skipped += o.Skipped
	c.Time += o.Time
}

// junit is the JUnit report of the run that ended with t: a suite for each
// round and a test for each request. The rounds that never began are one
// suite, since there may be very many.
func (rep *runReport) junit(t engine.RunTotals) []byte {
	name := clean(string(rep.plan.Ref))
	out := junitSuites{Name: name}
	for _, r := range rep.rounds {
		s := junitSuite{Name: name, Timestamp: rep.startOf(r).UTC().Format("2006-01-02T15:04:05")}
		if h := engine.RoundName(r.iteration, rep.iterations, r.row, rep.rows); h != "" {
			s.Name += ", " + h
		}
		if rep.env != "" {
			s.Properties = &junitProperties{[]junitProperty{{Name: "environment", Value: rep.env}}}
		}
		for _, q := range rep.complete(r) {
			s.addCase(junitCase{Name: clean(string(q.ref)), Class: name, Time: junitSeconds(q.duration)}, q.status, q.reason)
		}
		out.Suites = append(out.Suites, s)
	}
	if left := t.Requests/len(rep.plan.Requests) - len(rep.rounds); left > 0 {
		what := "iteration"
		if rep.rows > 0 {
			what = "row"
		}
		s := junitSuite{Name: name + ", " + counted(left, what) + " not run"}
		s.addCase(junitCase{Name: counted(left, what) + " not run", Class: name}, notRun, "not run")
		out.Suites = append(out.Suites, s)
	}
	for _, s := range out.Suites {
		out.add(s.junitCounts)
	}
	text, _ := xml.MarshalIndent(out, "", "  ") // nothing in it can fail
	return append(append([]byte(xml.Header), text...), '\n')
}

// addCase adds the test c, which ended as status because of reason.
func (s *junitSuite) addCase(c junitCase, status engine.RunStatus, reason string) {
	n := junitCounts{Tests: 1, Time: c.Time}
	why := &junitReason{Message: reason, Text: reason}
	switch status {
	case engine.RunPassed:
	case engine.RunFailed:
		c.Failure, n.Failures = why, 1
	case engine.RunSkipped, notRun:
		c.Skipped, n.Skipped = why, 1
	default:
		c.Error, n.Errors = why, 1
	}
	s.add(n)
	s.Cases = append(s.Cases, c)
}

// startOf is when the first request of r that was sent was sent, or when the
// run began.
func (rep *runReport) startOf(r round) time.Time {
	for _, q := range r.requests {
		if !q.started.IsZero() {
			return q.started
		}
	}
	return rep.started
}
