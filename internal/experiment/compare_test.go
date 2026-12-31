package experiment

import (
	"context"
	"errors"
	"testing"

	"sentinel/internal/investigate"
	"sentinel/internal/lab"
)

func TestMeasureIndependentAlternatives(t *testing.T) {
	const n = investigate.VerifySize
	for _, test := range []struct {
		fault    lab.Fault
		failures [4]int
	}{
		{lab.Pool, [4]int{n, 0, n, n}},
		{lab.Payments, [4]int{n, n, 0, n}},
		{lab.Inventory, [4]int{n / 2, n / 2, n / 2, 0}},
		{lab.Compound, [4]int{n, n, n / 2, n}},
	} {
		t.Run(string(test.fault), func(t *testing.T) {
			t.Parallel()
			result, err := Compare(t.Context(), lab.Config{Fault: test.fault, Variant: 1})
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Branches) != 4 {
				t.Fatal("missing alternative")
			}
			ids := map[string]bool{}
			for i, branch := range result.Branches {
				s := branch.Sample
				if branch.Start.Total != investigate.CurrentSize || branch.Start.Failed != result.Branches[0].Start.Failed || s.Total != n || s.Failed != test.failures[i] || len(s.Examples) == 0 {
					t.Errorf("%s failures %d/%d, expected %d", branch.Action, s.Failed, s.Total, test.failures[i])
				}
				if (s.Version == lab.Stable) != (branch.Action == lab.Rollback) {
					t.Error("version from another branch")
				}
				for _, tr := range s.Examples {
					if ids[tr.ID] || tr.ID == "" || len(tr.Spans) < 2 {
						t.Errorf("invalid trace %s", tr.ID)
					}
					ids[tr.ID] = true
				}
			}
		})
	}
}

func TestCanceledExperimentStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Compare(ctx, lab.Config{Fault: lab.Pool}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
