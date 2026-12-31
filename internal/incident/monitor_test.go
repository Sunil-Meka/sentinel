package incident

import (
	"context"
	"errors"
	"testing"
	"time"

	"sentinel/internal/lab"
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

// Requests enter the ring when they finish. A slow one may start before the
// operator's click and finish afterwards. It must not count as a fresh probe.
func TestSampleRejectsRequestsStartedBeforeApproval(t *testing.T) {
	marker := time.Now()
	m := newMonitor()
	record := func(id string, delta time.Duration) {
		m.add(m.mark(), lab.Trace{ID: id, At: marker.Add(delta)}, nil)
	}
	record("in-flight", -time.Millisecond)
	record("after", time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := m.sample(ctx, 2, marker); !errors.Is(err, context.Canceled) {
		t.Fatalf("included an in-flight request: %v, %v", got, err)
	}
	record("new", 2*time.Millisecond)
	got, err := m.sample(t.Context(), 2, marker)
	if err != nil || len(got) != 2 || got[0].ID != "after" || got[1].ID != "new" {
		t.Fatal(got, err)
	}
	m.boundary()
	if got, err := m.sample(ctx, 2, time.Time{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("included a previous generation: %v, %v", got, err)
	}
}
