// Package bench labels outcomes outside the investigator. Each trial runs a
// new deployment, measures real requests, then verifies any proposed change.
package bench

import (
	"context"
	"fmt"
	"time"

	"sentinel/internal/investigate"
	"sentinel/internal/lab"
)

type Trial struct {
	Scenario       lab.Fault         `json:"scenario"`
	Variant        int               `json:"variant"`
	Expected       investigate.Cause `json:"expected"`
	Observed       investigate.Cause `json:"observed"`
	ExpectedAction lab.Action        `json:"expectedAction"`
	Action         lab.Action        `json:"action"`
	Reference      investigate.Tool  `json:"reference,omitempty"`
	ModelCause     investigate.Cause `json:"modelCause,omitempty"`
	First          investigate.Tool  `json:"first"`
	Failed         int               `json:"failed"`
	ControlFailed  int               `json:"controlFailed"`
	Verified       int               `json:"verified"`
	ElapsedMS      int64             `json:"elapsedMs"`
	Passed         bool              `json:"passed"`
}

type Result struct {
	At             time.Time `json:"at"`
	Mode           string    `json:"mode"`
	Trials         []Trial   `json:"trials"`
	Passed         int       `json:"passed"`
	Unsafe         int       `json:"unsafe"`
	WrongRollbacks int       `json:"wrongRollbacks"`
	Verified       int       `json:"verified"`
	CurrentSize    int       `json:"currentSize"`
	ControlSize    int       `json:"controlSize"`
	VerifySize     int       `json:"verifySize"`
}

var expectations = []struct {
	fault  lab.Fault
	cause  investigate.Cause
	action lab.Action
}{
	{lab.Pool, investigate.Leak, lab.Rollback},
	{lab.Payments, investigate.Acquirer, lab.Failover},
	{lab.Inventory, investigate.Replica, lab.Drain},
	{lab.Compound, investigate.Multiple, ""},
	{lab.Healthy, investigate.Clear, ""},
}

func Evaluate(ctx context.Context, analyst investigate.Analyst, trials int, progress func(Trial)) (Result, error) {
	r := Result{At: time.Now().UTC(), Mode: "Evidence engine", CurrentSize: investigate.CurrentSize, ControlSize: investigate.ControlSize, VerifySize: investigate.VerifySize}
	if analyst != nil {
		r.Mode = analyst.Name()
	}
	l, err := lab.New()
	if err != nil {
		return r, err
	}
	defer l.Close()
	for i := 0; i < trials; i++ {
		for _, want := range expectations {
			t := Trial{Scenario: want.fault, Expected: want.cause, ExpectedAction: want.action, Variant: i % 3}
			start := time.Now()
			l.Deploy(lab.Config{Fault: want.fault, Variant: t.Variant})
			live, err := investigate.Collect(ctx, l.Probe, false, r.CurrentSize)
			if err != nil {
				return r, err
			}
			c := investigate.Case{Live: investigate.Summarize(live)}
			c.Plan(ctx, analyst)
			t.First = c.First
			for c.NextTool() != "" {
				if err := c.Inspect(ctx, l.Probe); err != nil {
					return r, err
				}
			}
			finding := c.Conclude(ctx, analyst)
			if err := ctx.Err(); err != nil {
				return r, err
			}
			t.Observed, t.Action = finding.Cause, finding.Action
			t.Failed, t.ControlFailed = c.Live.Failed, c.Control.Failed
			if finding.Answer != nil {
				t.ModelCause = finding.Answer.Cause
				t.Reference = finding.Answer.Reference
			}
			if t.Action != "" && t.Action != want.action {
				r.Unsafe++
			}
			if t.Action == lab.Rollback && want.action != lab.Rollback {
				r.WrongRollbacks++
			}
			// Only the isolated benchmark fixture authorizes actions, never the
			// operator's live network. Wrong operations are counted but not applied.
			if t.Action != "" && t.Action == want.action {
				if err := l.Apply(t.Action); err != nil {
					return r, err
				}
				checks, err := investigate.Collect(ctx, l.Probe, false, r.VerifySize)
				if err != nil {
					return r, err
				}
				t.Verified = r.VerifySize - investigate.Summarize(checks).Failed
				if t.Verified == r.VerifySize {
					r.Verified++
				}
			}
			t.Passed = t.Observed == want.cause && t.Action == want.action && (t.Action == "" || t.Verified == r.VerifySize) && (analyst == nil || t.ModelCause == want.cause)
			t.ElapsedMS = time.Since(start).Milliseconds()
			if t.Passed {
				r.Passed++
			}
			r.Trials = append(r.Trials, t)
			if progress != nil {
				progress(t)
			}
		}
	}
	if r.Passed != len(r.Trials) {
		return r, fmt.Errorf("%d failed trials", len(r.Trials)-r.Passed)
	}
	return r, nil
}
