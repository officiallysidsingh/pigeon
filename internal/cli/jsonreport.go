package cli

import (
	"bytes"
	"encoding/json"
	"strconv"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
)

// jsonReport fixes the keys and their order of the JSON report.
type jsonReport struct {
	Version     int         `json:"version"`
	Run         string      `json:"run"`
	Environment string      `json:"environment"`
	Started     time.Time   `json:"started"`
	DurationMS  int64       `json:"duration_ms"`
	Cancelled   bool        `json:"cancelled"`
	Totals      jsonTotals  `json:"totals"`
	Iterations  []jsonRound `json:"iterations"`
}

type jsonTotals struct {
	Requests int `json:"requests"`
	Passed   int `json:"passed"`
	Failed   int `json:"failed"`
	Errors   int `json:"errors"`
	Skipped  int `json:"skipped"`
	Stopped  int `json:"stopped"`
	NotRun   int `json:"not_run"`
}

type jsonRound struct {
	Iteration int            `json:"iteration"`
	Row       int            `json:"row,omitempty"`
	Requests  []jsonReported `json:"requests"`
}

// jsonReported has a status for a REST request that was answered and a code
// for a gRPC one.
type jsonReported struct {
	Ref        string     `json:"ref"`
	Kind       core.Kind  `json:"kind,omitempty"`
	Method     string     `json:"method,omitempty"`
	Address    string     `json:"address,omitempty"`
	Status     int        `json:"status,omitempty"`
	Code       string     `json:"code,omitempty"`
	Result     string     `json:"result"`
	Reason     string     `json:"reason"`
	Started    *time.Time `json:"started,omitempty"`
	DurationMS int64      `json:"duration_ms"`
	jsonResults
}

// json is the JSON report of the run that ended with t: one line, with <, >
// and & as they are.
func (rep *runReport) json(t engine.RunTotals) []byte {
	out := jsonReport{Version: 1, Run: string(rep.plan.Ref), Environment: rep.env, Started: rep.started.UTC(),
		DurationMS: milliseconds(t.Duration), Cancelled: t.Cancelled,
		Totals: jsonTotals{Requests: t.Requests, Passed: t.Passed, Failed: t.Failed, Errors: t.Errors + t.Unsent,
			Skipped: t.Skipped, Stopped: t.Stopped, NotRun: t.NotRun}}
	for _, r := range rep.rounds {
		round := jsonRound{Iteration: r.iteration, Row: r.row}
		for _, q := range rep.complete(r) {
			round.Requests = append(round.Requests, q.json())
		}
		out.Iterations = append(out.Iterations, round)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(out) // nothing in it can fail
	return b.Bytes()
}

func (q reported) json() jsonReported {
	out := jsonReported{Ref: string(q.ref), Kind: q.kind, Method: q.method, Address: q.address, Result: string(q.status),
		Reason: q.reason, DurationMS: milliseconds(q.duration), jsonResults: q.results}
	if q.status == engine.RunUnsent {
		out.Result = string(engine.RunError)
	}
	if !q.started.IsZero() {
		at := q.started.UTC()
		out.Started = &at
	}
	if q.kind == core.KindREST {
		out.Status, _ = strconv.Atoi(q.code) // "" is none
	} else {
		out.Code = q.code
	}
	return out
}

func milliseconds(d time.Duration) int64 { return d.Round(time.Millisecond).Milliseconds() }
