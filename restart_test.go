//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/testsuite"

	"sentinel/internal/incident"
	"sentinel/internal/lab"
)

// Start only processes owned by this test. A zero port asks the console to
// choose a free listener, so it cannot send a drill to an existing session.
func launch(t *testing.T, ctx context.Context, binary, data, port string) (string, func()) {
	t.Helper()
	log, err := os.CreateTemp(t.TempDir(), "console-*.log")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, binary, "-port", "0", "-data", data, "-temporal-port", port)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		_ = log.Close()
		t.Fatal(err)
	}
	_ = log.Close()
	crash := sync.OnceFunc(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	t.Cleanup(crash)
	pattern := regexp.MustCompile(`Sentinel\s+(http://127\.0\.0\.1:\d+)`)
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); {
		b, _ := os.ReadFile(log.Name())
		if m := pattern.FindSubmatch(b); m != nil {
			return string(m[1]), crash
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, _ := os.ReadFile(log.Name())
	t.Fatalf("console did not start: %s", b)
	return "", nil
}

func TestTemporalSurvivesProcessDeath(t *testing.T) {
	cli, err := exec.LookPath("temporal")
	if err != nil {
		t.Fatal("install the Temporal CLI before running this integration test")
	}
	if _, err := embedded.Open("web/static/app/index.html"); err != nil {
		t.Fatal("run SENTINEL_MODE=build ./start before this test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	dir := t.TempDir()
	binary, state := filepath.Join(dir, "sentinel"), filepath.Join(dir, "state")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	server, err := testsuite.StartDevServer(ctx, testsuite.DevServerOptions{
		ExistingPath: cli, DBFilename: filepath.Join(dir, "test.db"), LogLevel: "error",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Stop(); err != nil {
			t.Error(err)
		}
	})
	_, port, err := net.SplitHostPort(server.FrontendHostPort())
	if err != nil {
		t.Fatal(err)
	}

	console, crash := launch(t, ctx, binary, state, port)
	client := &http.Client{Transport: &http.Transport{}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	call := func(method, path string, body any, want int, out any) {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		if body == nil {
			b = nil
		}
		req, err := http.NewRequestWithContext(ctx, method, console+path, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Sentinel", "console")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s %s returned %s, want %d", method, path, res.Status, want)
		}
		if out != nil {
			if err := json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}
	status := func() *incident.Run {
		t.Helper()
		var s struct {
			Run  *incident.Run
			Meta struct{ Runner string }
		}
		call("GET", "/api/status", nil, 200, &s)
		if s.Meta.Runner != "Temporal" || s.Run == nil {
			t.Fatalf("unexpected status: %+v", s)
		}
		return s.Run
	}
	wait := func(stage incident.Stage) *incident.Run {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
			r := status()
			if r.Stage == stage {
				return r
			}
			if r.Terminal() {
				t.Fatalf("unexpected stage %s: %v", r.Stage, r.Events)
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s: %v", stage, status().Events)
		return nil
	}

	call("POST", "/api/runs", map[string]string{"scenario": "pool", "mode": "evidence"}, 201, nil)
	before := wait(incident.Awaiting)
	wid := "checkout-" + before.ID
	info, err := server.Client().DescribeWorkflowExecution(ctx, wid, "")
	if err != nil {
		t.Fatal(err)
	}
	runID := info.WorkflowExecutionInfo.Execution.RunId
	if runID == "" || before.Finding == nil || before.Finding.Action != lab.Rollback {
		t.Fatal("missing workflow or rollback proposal")
	}
	t.Logf("workflow %s at approval gate, terminating its worker", runID)
	crash()

	console, _ = launch(t, ctx, binary, state, port)
	resumed := status()
	if resumed.Stage != incident.Awaiting || resumed.ID != before.ID || resumed.Revision != before.Revision || resumed.Approved || resumed.Applied != "" {
		t.Fatalf("operator boundary lost after restart: %+v", resumed)
	}
	decision := map[string]any{"decision": "approve", "revision": before.Revision, "action": "rollback"}
	path := fmt.Sprintf("/api/runs/%s/decision", before.ID)
	call("POST", path, decision, 200, nil)
	call("POST", path, decision, 409, nil)
	verified := wait(incident.Resolved)
	if verified.ID != before.ID || verified.Applied != lab.Rollback || verified.Verification == nil || verified.Verification.Failed != 0 || verified.Verification.Total != 24 || verified.Verification.Version != lab.Stable {
		t.Fatalf("recovery did not survive: %v", verified.Events)
	}
	// A second workflow with the same business ID must not mask a lost run.
	if err := server.Client().GetWorkflow(ctx, wid, runID).Get(ctx, nil); err != nil {
		t.Fatal(err)
	}
	latest, err := server.Client().DescribeWorkflowExecution(ctx, wid, "")
	if err != nil || latest.WorkflowExecutionInfo.Execution.RunId != runID {
		t.Fatal("workflow was replaced", err)
	}
	t.Log("same Temporal run completed, duplicate approval rejected, 24/24 checks passed")
}
