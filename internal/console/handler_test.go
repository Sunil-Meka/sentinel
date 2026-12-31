package console

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"sentinel/internal/incident"
	"sentinel/internal/runner"
)

func TestHTTPBoundary(t *testing.T) {
	e, err := incident.New(t.TempDir(), nil, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	d := runner.Local(context.Background(), e)
	defer d.Close()
	c := Console{Engine: e, Runner: d, Assets: fstest.MapFS{}}
	handler := c.Handler(7474)
	const local = "http://127.0.0.1:7474"
	const valid = `{"scenario":"mystery","mode":"evidence"}`
	post := func(origin, host, header, body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", host+"/api/runs", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel", header)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%d want %d: %s", w.Code, want, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "Fault") || strings.Contains(w.Body.String(), "Variant") {
			t.Fatal("hidden injection configuration leaked")
		}
	}
	post("http://example.com", local, "console", valid, 403)
	post("", "http://example.com:7474", "console", valid, 403)
	post("", local, "", valid, 403)
	post(local, local, "console", valid+"{}", 400)
	post(local, local, "console", `{"scenario":"pool","mode":"evidence","command":"noop"}`, 400)
	post(local, local, "console", `{"scenario":"other","mode":"model"}`, 400)
	post(local, local, "console", valid, 201)
	post(local, local, "console", valid, 409)
	for _, path := range []string{"/api/status", "/metrics", "/api/history", fmt.Sprintf("/api/reports/%s", e.Current().ID)} {
		r := httptest.NewRequest(http.MethodGet, local+path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Content-Security-Policy") == "" || strings.Contains(w.Body.String(), "Fault") {
			t.Fatal(path, w.Code)
		}
	}
}
