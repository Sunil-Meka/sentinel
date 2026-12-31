package investigate

import (
	"context"
	"errors"
	"testing"

	"sentinel/internal/lab"
)

func incidentFixture() Case {
	return Case{
		Live:     Window{Total: 20, Failed: 14, Full: 14, Occupied: 6, Limit: 6, Version: lab.Candidate, Signals: []Signal{{Service: "checkout", Error: "workers_exhausted", Code: 503, Count: 14}}},
		Control:  Window{Total: 8, Version: lab.Stable},
		Evidence: []Evidence{{Tool: CheckWorkers}, {Tool: TraceFailures}, {Tool: CompareRelease}},
	}
}

type fake struct {
	cause Cause
	fail  bool
}

func (fake) Name() string { return "test" }
func (f fake) Choose(context.Context, Window) (Tool, error) {
	if f.fail {
		return "", errors.New("offline")
	}
	return CompareRelease, nil
}
func (f fake) Assess(context.Context, Case) (Answer, error) {
	return Answer{Cause: f.cause, Reference: CheckWorkers, Summary: "test assessment"}, nil
}

func TestPolicyRequiresControlAndAttribution(t *testing.T) {
	c := incidentFixture()
	if f := Policy(c.Live, c.Control); f.Action != lab.Rollback {
		t.Fatal(f)
	}
	for _, change := range []func(*Case){
		func(c *Case) { c.Live.Total-- },
		func(c *Case) { c.Control.Version = lab.Candidate },
		func(c *Case) { c.Control.Total-- },
		func(c *Case) { c.Control.Failed++ },
		func(c *Case) { c.Live.Version = "mixed" },
		func(c *Case) { c.Live.Full-- },
		func(c *Case) { c.Live.Signals[0].Error = "timeout" },
	} {
		c := incidentFixture()
		change(&c)
		if f := Policy(c.Live, c.Control); f.Action != "" {
			t.Fatalf("action without proof: %+v", f)
		}
	}
}
func TestDisagreementSuppressesAction(t *testing.T) {
	c := incidentFixture()
	ctx := context.Background()
	m := fake{cause: Acquirer}
	c.Plan(ctx, m)
	f := c.Conclude(ctx, m)
	if c.First != CompareRelease || f.Action != "" || f.Block == "" || f.Answer.Cause != Acquirer {
		t.Fatal(f)
	}
	c = incidentFixture()
	c.Plan(ctx, fake{fail: true})
	f = c.Conclude(ctx, m)
	if c.Warning == "" || f.Answer != nil || f.Action != lab.Rollback {
		t.Fatal("unmarked fallback")
	}
}
func TestP95NearestRank(t *testing.T) {
	if P95(nil) != 0 || P95([]float64{2, 3, 9, 1}) != 9 {
		t.Fatal("bad percentile")
	}
	s := make([]float64, 20)
	s[8] = 100
	if P95(s) != 0 {
		t.Fatal("outlier should be above p95")
	}
}
