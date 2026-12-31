package incident

import (
	"context"
	"sentinel/internal/lab"
	"testing"
)

func TestEdgesFollowActualTraceParents(t *testing.T) {
	l, err := lab.New()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	m := newMonitor()
	record := func() {
		m.boundary()
		tr, err := l.Probe(context.Background(), false)
		if err != nil {
			t.Fatal(err)
		}
		m.add(m.mark(), tr, nil)
	}
	l.Deploy(lab.Config{Fault: lab.Payments})
	record()
	s := m.Snapshot()
	if s.Links["inventory/ledger"] == nil || s.Links["payments/ledger"] != nil || s.Links["checkout/payments"].Failed != 1 {
		t.Fatalf("unexpected links: %+v", s.Links)
	}
	if s.Services["payments"].Sources != 1 || s.Services["gateway"].Sources != 0 {
		t.Fatal("failure attribution lost")
	}
	if err := l.Apply(lab.Failover); err != nil {
		t.Fatal(err)
	}
	record()
	s = m.Snapshot()
	if s.Services["ledger"].Count != 2 || s.Links["payments/ledger"].Count != 1 || s.Services["payments"].Failed != 0 {
		t.Fatal("incorrect recovered route")
	}
}
