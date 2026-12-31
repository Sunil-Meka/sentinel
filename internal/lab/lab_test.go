package lab

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

func newLab(t *testing.T) *Lab {
	t.Helper()
	l, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

func probe(t *testing.T, l *Lab, control bool) Trace {
	t.Helper()
	tr, err := l.Probe(context.Background(), control)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestTraceTree(t *testing.T) {
	l := newLab(t)
	a := probe(t, l, false)
	if a.Code != 204 || a.Version != Stable || len(a.Spans) != 6 || len(a.ID) != 32 || a.Occupied != 0 {
		t.Fatalf("%+v", a)
	}
	parents := map[string]string{}
	for _, s := range a.Spans {
		want := map[string]string{"checkout": "gateway", "inventory": "checkout", "payments": "checkout"}[s.Service]
		if s.Service == "ledger" {
			want = "inventory"
			if s.Operation == "POST /charges" {
				want = "payments"
			}
		}
		if s.MS <= 0 || len(s.ID) != 16 || parents[s.Parent] != want || s.Offset+s.MS > a.MS+.003 {
			t.Errorf("%+v", s)
		}
		parents[s.ID] = s.Service
	}
	if b := probe(t, l, false); b.ID == a.ID {
		t.Error("trace reused")
	}
	// Direct calls cannot send arbitrary internal traffic.
	r, err := http.Post(l.endpoints["gateway"]+"/checkout", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 404 {
		t.Fatal(r.StatusCode)
	}
}

func TestRolloutAndControl(t *testing.T) {
	l := newLab(t)
	addr := l.endpoints["gateway"]
	for _, tc := range []struct {
		fault         Fault
		wrong, fix    Action
		status        int
		controlBroken bool
	}{
		{Pool, Failover, Rollback, 503, false},
		{Payments, Rollback, Failover, 502, true},
		{Inventory, Rollback, Drain, 504, true},
	} {
		t.Run(string(tc.fault), func(t *testing.T) {
			l.Deploy(Config{Fault: tc.fault})
			for i := 0; i < 8; i++ {
				probe(t, l, false)
			}
			a := probe(t, l, false)
			if a.Code != tc.status {
				a = probe(t, l, false)
			}
			if a.Code != tc.status || a.Version != Candidate {
				t.Fatalf("did not fail: %+v", a)
			}
			if tc.fault == Pool && a.Occupied != a.Limit {
				t.Fatal("expected all workers busy")
			}
			probe(t, l, true)
			b := probe(t, l, true)
			if !b.Control || b.Version != Stable || (b.Code >= 500) != tc.controlBroken {
				t.Fatalf("unexpected control: %+v", b)
			}
			if err := l.Apply(tc.wrong); err != nil {
				t.Fatal(err)
			}
			probe(t, l, false)
			if probe(t, l, false).Code != tc.status {
				t.Fatal("unrelated action cured incident")
			}
			for range 2 {
				if err := l.Apply(tc.fix); err != nil {
					t.Fatal(err)
				}
				for range 3 {
					if got := probe(t, l, false); got.Code != 204 || got.Occupied != 0 {
						t.Fatalf("failed to restore: %+v", got)
					}
				}
			}
			if l.endpoints["gateway"] != addr {
				t.Fatal("gateway changed")
			}
		})
	}
	if l.Apply("arbitrary") == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestConcurrentTrafficAndDeployment(t *testing.T) {
	l := newLab(t)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 6 {
				tr, err := l.Probe(context.Background(), i == 0)
				if err != nil || len(tr.Spans) < 2 {
					t.Errorf("probe: %v %v", err, tr)
				}
			}
		}()
	}
	for range 3 {
		l.Deploy(Config{Fault: Pool})
		_ = l.Apply(Rollback)
	}
	wg.Wait()
}
