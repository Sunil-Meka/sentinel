package incident

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestComparisonLeavesOperatorDecisionAlone(t *testing.T) {
	t.Parallel()
	e, _ := running(t, t.TempDir(), nil)
	r, err := e.Start("payments", "evidence")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Compare(t.Context(), r.ID); !errors.Is(err, ErrConflict) {
		t.Fatal("premature comparison", err)
	}
	r = until(t, e, r.ID, Awaiting)
	result, err := e.Compare(t.Context(), r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Branches[1].Sample.Failed != 24 || result.Branches[2].Sample.Failed != 0 {
		t.Fatal("unexpected comparison")
	}
	if e.Current() != r || r.Applied != "" || r.Approved {
		t.Fatal("live incident changed")
	}
	live, err := e.net.Probe(t.Context(), false)
	if err != nil || live.Code != 502 {
		t.Fatalf("live provider changed: %d, %v", live.Code, err)
	}
	d, err := e.Decide(r.ID, r.Revision, "decline", r.Finding.Action)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Reset(d.ID, d.Revision); err != nil {
		t.Fatal(err)
	}
	// Never infer a replay from the current fault, or from the diagnosis.
	other, err := e.Start("inventory", "evidence")
	if err != nil {
		t.Fatal(err)
	}
	old, err := e.Compare(t.Context(), r.ID)
	if err != nil || old.Branches[2].Sample.Failed != 0 || e.Current() != other {
		t.Fatal("wrong scenario after archive", err)
	}
	archived, err := e.Report(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(archived)
	if strings.Contains(string(b), "Variant") || strings.Contains(string(b), "Config") || archived.Stage != Declined {
		t.Fatal("archived private details exposed")
	}
}
