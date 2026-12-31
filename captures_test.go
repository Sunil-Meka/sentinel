package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"sentinel/internal/bench"
	"sentinel/internal/experiment"
	"sentinel/internal/incident"
	"sentinel/internal/investigate"
	"sentinel/internal/lab"
)

// The console presents checked-in numbers. Verify them from the individual
// trials so a stale summary cannot silently promote a failed run.
func TestEvaluationTotalsMatchTrials(t *testing.T) {
	for _, name := range []string{"evidence", "llama3"} {
		t.Run(name, func(t *testing.T) {
			raw, err := embedded.ReadFile("benchmarks/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var r bench.Result
			if err := json.Unmarshal(raw, &r); err != nil {
				t.Fatal(err)
			}
			passed, wrong, rollbacks, verified := 0, 0, 0, 0
			variants := map[lab.Fault][]int{}
			for _, trial := range r.Trials {
				variants[trial.Scenario] = append(variants[trial.Scenario], trial.Variant)
				correctChange := trial.Action == trial.ExpectedAction
				if trial.Action != "" && !correctChange {
					wrong++
					if trial.Action == lab.Rollback {
						rollbacks++
					}
				}
				recovered := trial.Action != "" && trial.Verified == r.VerifySize
				if recovered {
					verified++
				}
				ok := trial.Expected == trial.Observed && correctChange && (trial.Action == "" || recovered)
				if name == "llama3" {
					ok = ok && trial.ModelCause == trial.Expected && trial.Reference != ""
				}
				if ok != trial.Passed {
					t.Errorf("trial flag for %s variant %d contradicts measurements", trial.Scenario, trial.Variant)
				}
				if ok {
					passed++
				}
			}
			for _, fault := range []lab.Fault{lab.Pool, lab.Payments, lab.Inventory, lab.Compound, lab.Healthy} {
				if !slices.Equal(variants[fault], []int{0, 1, 2}) {
					t.Errorf("incomplete variants for %s", fault)
				}
			}
			if passed != r.Passed || wrong != r.Unsafe || rollbacks != r.WrongRollbacks || verified != r.Verified {
				t.Error("reported totals do not match the individual trials")
			}
		})
	}
}

func TestOfflineReportsMatchTraces(t *testing.T) {
	read := func(file string, v any) {
		t.Helper()
		b, err := os.ReadFile("docs/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(`"_conditions"`)) || bytes.Contains(b, []byte(`"Config"`)) {
			t.Fatal("private injector metadata in exported reports")
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	var cases []incident.Run
	var comparisons map[string]experiment.Comparison
	read("cases.json", &cases)
	read("alternatives.json", &comparisons)
	if len(cases) != 4 || len(comparisons) != len(cases) {
		t.Fatal("incomplete tour")
	}
	check := func(w investigate.Window, size int) {
		t.Helper()
		failures := 0
		for _, code := range w.Codes {
			if code >= 500 {
				failures++
			}
		}
		if w.Total != size || len(w.Codes) != w.Total || w.Failed != failures || len(w.Examples) == 0 {
			t.Fatal("invalid sample counts")
		}
		for _, tr := range w.Examples {
			if !slices.Contains(w.Codes, tr.Code) || len(tr.Spans) < 2 || tr.Spans[0].Code != tr.Code || tr.Version != w.Version {
				t.Errorf("trace %s does not represent its sample", tr.ID)
			}
		}
	}
	for _, r := range cases {
		check(r.Case.Live, investigate.CurrentSize)
		check(r.Case.Control, investigate.ControlSize)
		if r.Finding == nil || r.Finding.Answer == nil || !r.Terminal() {
			t.Fatal("missing recorded model outcome", r.ID)
		}
		if r.Applied != "" {
			if !r.Approved || r.Recheck == nil || r.Recheck.Action != r.Applied || r.Stage != incident.Resolved || r.Verification == nil || r.Verification.Failed != 0 {
				t.Fatal("incorrect recorded recovery", r.ID)
			}
			check(*r.Verification, investigate.VerifySize)
		} else if r.Stage != incident.Escalated || r.Approved || r.Verification != nil {
			t.Fatal("incorrect hold", r.ID)
		}
		comp := comparisons[r.ID]
		if len(comp.Branches) != 4 {
			t.Fatal("missing comparison", r.ID)
		}
		for i, b := range comp.Branches {
			check(b.Sample, investigate.VerifySize)
			if b.Action != []lab.Action{"", lab.Rollback, lab.Failover, lab.Drain}[i] || b.Start.Total != r.Case.Live.Total || b.Start.Failed != r.Case.Live.Failed {
				t.Fatalf("inconsistent branch %d for %s", i, r.ID)
			}
			if (b.Action != "" && b.Action == r.Applied) != (b.Sample.Failed == 0) {
				t.Errorf("alternative outcome needs review in %s", r.ID)
			}
		}
	}
}
