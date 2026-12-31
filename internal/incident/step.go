package incident

import (
	"context"
	"errors"
	"fmt"
	"time"

	"sentinel/internal/investigate"
)

// Result tells either runner whether to advance, wait for an operator, or exit.
type Result string

const (
	Continue Result = "continue"
	Wait     Result = "wait"
	Done     Result = "done"
)

func next(r *Run) Result {
	if r == nil || r.Terminal() {
		return Done
	}
	if r.Stage == Awaiting {
		return Wait
	}
	return Continue
}

// Step advances at most one durable stage. Work runs outside the state mutex.
// Compare the original immutable snapshot before committing so a late activity
// cannot write into a canceled drill, a new incident or a stale revision.
func (e *Engine) Step(ctx context.Context, id string) (Result, error) {
	e.work.Lock()
	defer e.work.Unlock()
	e.mu.Lock()
	c := e.active
	old := c.Run
	if old == nil || old.ID != id {
		e.mu.Unlock()
		return Done, nil
	}
	if n := next(old); n != Continue {
		e.mu.Unlock()
		return n, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 80*time.Second)
	e.cancelStep = cancel
	e.mu.Unlock()
	defer cancel()

	r := *old
	err := e.advance(ctx, &r)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cancelStep = nil
	if old != e.active.Run {
		return Done, nil
	}
	if err != nil {
		return Continue, err
	}
	if err := ctx.Err(); err != nil {
		return Continue, err
	}
	c.Run = &r
	if err := e.commitLocked(c); err != nil {
		return Continue, err
	}
	return next(&r), nil
}

func (e *Engine) advance(ctx context.Context, r *Run) error {
	var analyst investigate.Analyst
	if r.Mode == "model" {
		analyst = e.analyst
		if analyst == nil || r.Case.Model != "" && r.Case.Model != analyst.Name() {
			r.Case.Warning = "The original model is unavailable. This investigation uses the evidence engine."
			analyst = nil
		}
	}
	switch r.Stage {
	case Detecting:
		traces, err := e.traffic.sample(ctx, investigate.CurrentSize, time.Time{})
		if err != nil {
			return err
		}
		w := investigate.Summarize(traces)
		r.Case.Live = w
		if w.Rate() < 20 {
			r.transition(Escalated, "Alert threshold not reached", "Fewer than 20% of the observed requests failed. No change proposed.")
			return nil
		}
		r.transition(Planning, "Checkout error rate reached "+fmt.Sprint(w.Rate())+"%", fmt.Sprintf("%d of %d requests failed in the detection window.", w.Failed, w.Total))
	case Planning:
		r.Case.Plan(ctx, analyst)
		text := "The evidence engine will check the failing spans, worker pool and previous release."
		if r.Case.Model != "" && r.Case.Warning == "" {
			text = r.Case.Model + " selected " + string(r.Case.First) + " first. All three checks are required."
		}
		r.transition(Inspecting, "Investigation started", text)
	case Inspecting:
		if err := r.Case.Inspect(ctx, e.net.Probe); err != nil {
			return err
		}
		result := r.Case.Evidence[len(r.Case.Evidence)-1]
		stage := Inspecting
		if r.Case.NextTool() == "" {
			stage = Reasoning
		}
		r.transition(stage, result.Title, result.Detail)
		r.Events[len(r.Events)-1].Tool = result.Tool
	case Reasoning:
		f := r.Case.Conclude(ctx, analyst)
		r.Finding = &f
		if f.Action == "" {
			detail := f.Summary
			if f.Block != "" {
				detail = f.Block
			}
			r.transition(Escalated, "Manual investigation required", detail)
		} else {
			r.transition(Awaiting, "Approval requested", f.Operation+". No changes have run.")
		}
	case Rechecking:
		if !r.Approved || r.Finding == nil || r.Finding.Action == "" {
			return errors.New("no approved action")
		}
		live, err := e.traffic.sample(ctx, investigate.CurrentSize, time.Now())
		if err != nil {
			return err
		}
		control, err := investigate.Collect(ctx, e.net.Probe, true, investigate.ControlSize)
		if err != nil {
			return err
		}
		a, b := investigate.Summarize(live), investigate.Summarize(control)
		f := investigate.Policy(a, b)
		r.Recheck = &Recheck{LiveFailures: a.Failed, ControlFailures: b.Failed, Action: f.Action}
		if f.Action != r.Finding.Action {
			r.transition(Escalated, "Evidence changed", "The fresh samples no longer justify the approved change. Nothing ran.")
		} else {
			r.transition(Applying, "Preflight passed", fmt.Sprintf("%d live requests and %d control probes confirmed the approved action.", a.Total, b.Total))
		}
	case Applying:
		if !r.Approved || r.Finding == nil || r.Finding.Action == "" || r.Recheck == nil || r.Recheck.Action != r.Finding.Action {
			return errors.New("preflight mismatch")
		}
		// The persisted Applying intent precedes the side effect. Replaying the
		// same absolute target after a crash is safe, even before the next save.
		if err := e.net.Apply(r.Finding.Action); err != nil {
			return err
		}
		e.traffic.boundary()
		r.Applied = r.Finding.Action
		r.transition(Verifying, "Change applied", r.Finding.Operation+". Checking fresh traffic.")
	case Verifying:
		traces, err := e.traffic.sample(ctx, investigate.VerifySize, time.Time{})
		if err != nil {
			return err
		}
		w := investigate.Summarize(traces)
		r.Verification = &w
		if w.Failed == 0 && w.Occupied == 0 {
			r.transition(Resolved, "Recovery verified", fmt.Sprintf("%d of %d checkout requests passed. No worker slots remained occupied.", w.Total, w.Total))
		} else {
			r.transition(Escalated, "Recovery check failed", "The latest requests did not meet the recovery criteria. No further changes will run.")
		}
	default:
		return errors.New("unsupported workflow stage")
	}
	return nil
}

// Fail is a terminal safety stop after repeated activity failures.
func (e *Engine) Fail(_ context.Context, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.active
	if c.Run == nil || c.Run.ID != id || next(c.Run) != Continue {
		return nil
	}
	r := *c.Run
	r.transition(Escalated, "Workflow stopped", "An investigation step failed repeatedly. Review the local logs and reset the sandbox.")
	c.Run = &r
	return e.commitLocked(c)
}
