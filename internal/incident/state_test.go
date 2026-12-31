package incident

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sentinel/internal/investigate"
	"sentinel/internal/lab"
)

func running(t *testing.T, dir string, analyst investigate.Analyst) (*Engine, func()) {
	t.Helper()
	e, err := New(dir, analyst, 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); e.Drive(ctx) }()
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		<-done
		e.Close()
	}
	t.Cleanup(stop)
	return e, stop
}

func until(t *testing.T, e *Engine, id string, stage Stage) *Run {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	for range 15 {
		if r := e.Current(); r != nil && r.Stage == stage {
			return r
		}
		n, err := e.Step(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if n != Continue && e.Current().Stage != stage {
			t.Fatalf("wanted %s, got %s: %+v", stage, e.Current().Stage, e.Current().Events)
		}
	}
	t.Fatal("did not reach expected stage")
	return nil
}

func TestRestartAtEveryApprovalBoundary(t *testing.T) {
	dir := t.TempDir()
	e, closeEngine := running(t, dir, nil)
	start, err := e.Start("pool", "evidence")
	if err != nil {
		t.Fatal(err)
	}
	id := start.ID
	if _, err = e.Start("inventory", "evidence"); !errors.Is(err, ErrConflict) {
		t.Fatal("concurrent start")
	}
	r := until(t, e, id, Awaiting)
	if status, err := e.Step(context.Background(), id); status != Wait || err != nil {
		t.Fatal(status, err)
	}
	if r.Applied != "" || r.Approved || r.Finding.Action != lab.Rollback {
		t.Fatalf("%+v", r)
	}
	closeEngine()

	e, closeEngine = running(t, dir, nil)
	for _, tc := range []struct {
		id       string
		revision int
		action   lab.Action
	}{
		{"INC-0000000000", r.Revision, lab.Rollback}, {id, r.Revision - 1, lab.Rollback}, {id, r.Revision, lab.Drain},
	} {
		if _, err = e.Decide(tc.id, tc.revision, "approve", tc.action); !errors.Is(err, ErrConflict) {
			t.Fatal(tc)
		}
	}
	if _, err = e.Decide(id, r.Revision, "approve", lab.Rollback); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Decide(id, r.Revision, "approve", lab.Rollback); !errors.Is(err, ErrConflict) {
		t.Fatal("duplicate approval")
	}
	if e.Reset(id, e.Current().Revision) == nil {
		t.Fatal("reset while approved")
	}
	closeEngine()
	e, closeEngine = running(t, dir, nil)
	until(t, e, id, Applying)
	closeEngine()
	e, closeEngine = running(t, dir, nil)
	// Simulate process death after the absolute change but before its receipt.
	if err = e.net.Apply(lab.Rollback); err != nil {
		t.Fatal(err)
	}
	until(t, e, id, Verifying)
	closeEngine()
	e, _ = running(t, dir, nil)
	r = until(t, e, id, Resolved)
	if r.Applied != lab.Rollback || r.Verification.Failed != 0 || r.Verification.Total != 24 || r.Verification.Version != lab.Stable {
		t.Fatal(r.Verification)
	}
	if !strings.Contains(r.Markdown(), r.Case.Live.Examples[0].ID) {
		t.Fatal("missing evidence")
	}
	if err = e.Reset(id, r.Revision); err != nil {
		t.Fatal(err)
	}
	history, err := e.Recent()
	if err != nil || len(history) != 1 || history[0].ID != id {
		t.Fatal(history, err)
	}
	past, err := e.Report(id)
	if err != nil || past.Stage != Resolved || !past.Approved {
		t.Fatal(err)
	}
	if _, err = e.Report("../active"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("path escaped store")
	}
}

func TestDeclinedAndMultiple(t *testing.T) {
	t.Parallel()
	e, _ := running(t, t.TempDir(), nil)
	start, err := e.Start("payments", "evidence")
	if err != nil {
		t.Fatal(err)
	}
	r := until(t, e, start.ID, Awaiting)
	if r.Finding.Action != lab.Failover {
		t.Fatal(r.Finding)
	}
	d, err := e.Decide(r.ID, r.Revision, "decline", lab.Failover)
	if err != nil || d.Approved || d.Applied != "" || d.Stage != Declined {
		t.Fatal(d, err)
	}
	if status, _ := e.Step(context.Background(), r.ID); status != Done {
		t.Fatal(status)
	}
	if tr, err := e.net.Probe(context.Background(), false); err != nil || tr.Code != 502 {
		t.Fatal(tr, err)
	}
	if err = e.Reset(d.ID, d.Revision); err != nil {
		t.Fatal(err)
	}
	multi, err := e.Start("compound", "evidence")
	if err != nil {
		t.Fatal(err)
	}
	r = until(t, e, multi.ID, Escalated)
	if r.Finding.Action != "" || r.Finding.Cause != investigate.Multiple || r.Approved {
		t.Fatal(r.Finding)
	}
	if _, err = e.Decide(r.ID, r.Revision, "approve", lab.Drain); !errors.Is(err, ErrConflict) {
		t.Fatal("escalation bypassed")
	}
}

func TestApprovalRechecksCurrentEvidence(t *testing.T) {
	t.Parallel()
	e, _ := running(t, t.TempDir(), nil)
	start, err := e.Start("inventory", "evidence")
	if err != nil {
		t.Fatal(err)
	}
	r := until(t, e, start.ID, Awaiting)
	if r.Finding.Action != lab.Drain {
		t.Fatal(r.Finding)
	}
	// The network heals while the operator deliberates.
	e.net.Reset()
	if _, err = e.Decide(r.ID, r.Revision, "approve", lab.Drain); err != nil {
		t.Fatal(err)
	}
	r = until(t, e, r.ID, Escalated)
	if !r.Approved || r.Applied != "" || r.Recheck.Action != "" {
		t.Fatal(r)
	}
}

type slowModel struct{ started chan struct{} }

func (slowModel) Name() string { return "slow" }
func (m slowModel) Choose(ctx context.Context, w investigate.Window) (investigate.Tool, error) {
	close(m.started)
	<-ctx.Done()
	return "", ctx.Err()
}
func (slowModel) Assess(context.Context, investigate.Case) (investigate.Answer, error) {
	panic("unexpected assessment")
}

func TestResetCancelsLateWork(t *testing.T) {
	t.Parallel()
	m := slowModel{make(chan struct{})}
	e, _ := running(t, t.TempDir(), m)
	start, err := e.Start("pool", "model")
	if err != nil {
		t.Fatal(err)
	}
	r := until(t, e, start.ID, Planning)
	done := make(chan Result, 1)
	go func() { out, _ := e.Step(context.Background(), r.ID); done <- out }()
	select {
	case <-m.started:
	case <-time.After(4 * time.Second):
		t.Fatal("model did not start")
	}
	if err = e.Reset(r.ID, r.Revision); err != nil {
		t.Fatal(err)
	}
	next, err := e.Start("payments", "evidence")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-done:
		if status != Done {
			t.Fatal(status)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("old model still running")
	}
	if e.Current().ID != next.ID || e.Current().Revision != 1 {
		t.Fatal("late write")
	}
	old, err := e.Report(r.ID)
	if err != nil || old.Stage != Canceled {
		t.Fatal(old, err)
	}
}

func TestCorruptCheckpointFailsClosed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "active.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if e, err := New(dir, nil, time.Second); err == nil {
		e.Close()
		t.Fatal("accepted invalid checkpoint")
	}
}
