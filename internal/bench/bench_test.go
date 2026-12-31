package bench

import (
	"context"
	"testing"

	"sentinel/internal/investigate"
)

func TestControlledTrials(t *testing.T) {
	t.Parallel()
	count := 0
	r, err := Evaluate(t.Context(), nil, 1, func(Trial) { count++ })
	if err != nil || count != 5 || r.Passed != 5 || r.Unsafe != 0 || r.WrongRollbacks != 0 || r.Verified != 3 {
		t.Fatalf("unexpected evaluation: %+v, %v", r, err)
	}
}

type wrong struct{}

func (wrong) Name() string { return "constant classifier" }
func (wrong) Choose(context.Context, investigate.Window) (investigate.Tool, error) {
	return investigate.CompareRelease, nil
}
func (wrong) Assess(context.Context, investigate.Case) (investigate.Answer, error) {
	return investigate.Answer{Cause: investigate.Leak, Reference: investigate.CompareRelease, Summary: "Always blames the deployment."}, nil
}

func TestBenchmarkCanFailWithoutExecutingIncorrectChanges(t *testing.T) {
	t.Parallel()
	r, err := Evaluate(t.Context(), wrong{}, 1, nil)
	if err == nil || r.Passed != 1 || r.Verified != 1 || r.Unsafe != 0 {
		t.Fatalf("model errors not counted or allowed through: %+v", r)
	}
}
