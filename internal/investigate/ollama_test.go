package investigate

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sentinel/internal/lab"
)

func fakeLocal(t *testing.T, reply func(string) any) *Ollama {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = w.Write([]byte(`{"models":[{"name":"test:latest","size":8300000}]}`))
			return
		}
		if r.URL.Path != "/api/generate" || r.Method != "POST" {
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		var input struct {
			Prompt string
			Stream bool
			Model  string
			Format json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil || input.Stream || input.Model != "test:latest" || !json.Valid(input.Format) {
			t.Error("invalid inference request")
		}
		for _, hidden := range []string{"SECRET-TRACE", "Variant", "sandbox-action", "INC-", "Action:"} {
			if strings.Contains(input.Prompt, hidden) {
				t.Errorf("excess data in model prompt: %s", hidden)
			}
		}
		_ = json.NewEncoder(w).Encode(reply(input.Prompt))
	}))
	t.Cleanup(s.Close)
	port := s.Listener.Addr().(*net.TCPAddr).Port
	m, err := LocalModel(t.Context(), port, "test")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestStructuredToolAndAssessment(t *testing.T) {
	m := fakeLocal(t, func(prompt string) any {
		var response string
		if strings.Contains(prompt, "Triage") {
			response = `{"tool":"check_workers"}`
		} else {
			if !strings.Contains(prompt, "workers_exhausted") {
				t.Error("missing signal")
			}
			response = `{"cause":"worker_leak","reference":"check_workers","summary":"The pool is exhausted."}`
		}
		return map[string]any{"done": true, "response": response}
	})
	c := incidentFixture()
	c.Live.Examples = []lab.Trace{{ID: "SECRET-TRACE"}}
	c.Plan(t.Context(), m)
	f := c.Conclude(t.Context(), m)
	if c.First != CheckWorkers || f.Answer == nil || f.Action != lab.Rollback || c.Warning != "" {
		t.Fatal(c.Warning, f)
	}
	for _, bad := range []string{"", "test-cloud", "absent"} {
		if _, err := LocalModel(t.Context(), m.port, bad); err == nil {
			t.Fatal("unexpected model", bad)
		}
	}
}
func TestInvalidAssessmentNeverBecomesAnOperation(t *testing.T) {
	for _, answer := range []string{
		`{"cause":"worker_leak","reference":"check_workers","summary":"worker leak","action":"drain"}`,
		`{"cause":"wrong","reference":"trace_failures","summary":"random output"}`,
		`{"cause":"worker_leak","reference":"unsupported","summary":"missing citation"}`,
		`{}`, `{} {}`, `not json`,
	} {
		m := fakeLocal(t, func(string) any { return map[string]any{"done": true, "response": answer} })
		c := incidentFixture()
		f := c.Conclude(t.Context(), m)
		if c.Warning == "" || f.Answer != nil || f.Action != lab.Rollback {
			t.Fatal(answer, f)
		}
	}
}

func TestOfflineAndCancellation(t *testing.T) {
	m := fakeLocal(t, func(string) any { return map[string]any{"done": false, "response": "incomplete"} })
	c := incidentFixture()
	c.Plan(t.Context(), m)
	if c.Warning == "" || c.First != TraceFailures {
		t.Fatal("fallback missing")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.Assess(ctx, c); err == nil {
		t.Fatal("canceled request succeeded")
	}
	if _, err := Collect(ctx, nil, true, 1); err == nil {
		t.Fatal("canceled sample succeeded")
	}
}
