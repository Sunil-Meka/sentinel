// Package console exposes a single-operator HTTP console on loopback.
package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"sentinel/internal/incident"
	"sentinel/internal/investigate"
	"sentinel/internal/lab"
	"sentinel/internal/runner"
)

type Console struct {
	Engine  *incident.Engine
	Runner  runner.Driver
	Assets  fs.FS
	Results []json.RawMessage
}

func (c *Console) Handler(port int) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/live", c.stream)
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		c.Engine.Touch()
		send(w, 200, map[string]any{"meta": c.meta(), "run": c.Engine.Current(), "metrics": c.Engine.Traffic().Snapshot()})
	})
	mux.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		records, err := c.Engine.Recent()
		if err != nil {
			respondError(w, err)
			return
		}
		send(w, 200, records)
	})
	mux.HandleFunc("GET /api/reports/{id}", c.report)
	mux.HandleFunc("GET /api/traces/{id}", func(w http.ResponseWriter, r *http.Request) {
		t, ok := c.Engine.Traffic().Trace(r.PathValue("id"))
		if !ok {
			send(w, 404, problem("Trace expired. Select a recent request."))
			return
		}
		send(w, 200, t)
	})
	mux.HandleFunc("GET /api/evaluations", func(w http.ResponseWriter, r *http.Request) { send(w, 200, c.Results) })
	mux.HandleFunc("POST /api/reports/{id}/compare", c.compare)
	mux.HandleFunc("POST /api/runs", c.start)
	mux.HandleFunc("POST /api/runs/{id}/decision", c.decide)
	mux.HandleFunc("POST /api/runs/{id}/reset", c.reset)
	mux.HandleFunc("GET /metrics", c.prometheus)
	mux.Handle("GET /", http.FileServerFS(c.Assets))
	host := "127.0.0.1:" + strconv.Itoa(port)
	local := "localhost:" + strconv.Itoa(port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		origin := r.Header.Get("Origin")
		if r.Host != host && r.Host != local || origin != "" && origin != "http://"+r.Host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			send(w, 403, problem("Use the local Sentinel console."))
			return
		}
		if r.Method == "POST" {
			if r.Header.Get("X-Sentinel") != "console" || strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]) != "application/json" {
				send(w, 403, problem("A local JSON console request is required."))
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 2048)
		}
		mux.ServeHTTP(w, r)
	})
}

func (c *Console) meta() any {
	return map[string]any{"runner": c.Runner.Name(), "model": c.Engine.Model(), "currentSize": investigate.CurrentSize, "controlSize": investigate.ControlSize, "verifySize": investigate.VerifySize, "stable": lab.Stable, "candidate": lab.Candidate}
}

func (c *Console) stream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	emit := func(event string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		return err
	}
	if emit("meta", c.meta()) != nil {
		return
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	var previous *incident.Run
	initial := true
	for {
		_ = rc.SetWriteDeadline(time.Now().Add(6 * time.Second))
		c.Engine.Touch()
		current := c.Engine.Current()
		if initial || current != previous {
			if emit("run", current) != nil {
				return
			}
			previous = current
			initial = false
		}
		if emit("metrics", c.Engine.Traffic().Snapshot()) != nil || rc.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		send(w, 400, problem("Invalid request body."))
		return false
	}
	return true
}
func problem(msg string) any { return map[string]string{"error": msg} }
func send(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func respondError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, os.ErrNotExist):
		send(w, 404, problem("Incident not found."))
	case errors.Is(err, incident.ErrComparing):
		send(w, 429, problem(err.Error()))
	case errors.Is(err, incident.ErrConflict):
		send(w, 409, problem(err.Error()))
	case errors.Is(err, incident.ErrInvalid):
		send(w, 400, problem(err.Error()))
	default:
		slog.Error("console request failed", "error", err)
		send(w, 500, problem("Could not save or read the incident. Check the local log."))
	}
}

func (c *Console) start(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scenario string
		Mode     string
	}
	if !read(w, r, &req) {
		return
	}
	run, err := c.Engine.Start(req.Scenario, req.Mode)
	if err != nil {
		respondError(w, err)
		return
	}
	c.Runner.Wake(run.ID)
	send(w, 201, run)
}
func (c *Console) decide(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Decision string
		Revision int
		Action   lab.Action
	}
	if !read(w, r, &req) {
		return
	}
	run, err := c.Engine.Decide(r.PathValue("id"), req.Revision, req.Decision, req.Action)
	if err != nil {
		respondError(w, err)
		return
	}
	c.Runner.Wake(run.ID)
	send(w, 200, run)
}
func (c *Console) reset(w http.ResponseWriter, r *http.Request) {
	var req struct{ Revision int }
	if !read(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	if err := c.Engine.Reset(id, req.Revision); err != nil {
		respondError(w, err)
		return
	}
	c.Runner.Wake(id)
	send(w, 200, nil)
}
func (c *Console) compare(w http.ResponseWriter, r *http.Request) {
	if !read(w, r, &struct{}{}) {
		return
	}
	result, err := c.Engine.Compare(r.Context(), r.PathValue("id"))
	if err != nil {
		if r.Context().Err() == nil {
			respondError(w, err)
		}
		return
	}
	send(w, http.StatusOK, result)
}

func (c *Console) report(w http.ResponseWriter, r *http.Request) {
	run, err := c.Engine.Report(r.PathValue("id"))
	if err != nil {
		respondError(w, err)
		return
	}
	if r.URL.Query().Get("format") == "md" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename="+run.ID+".md")
		_, _ = io.WriteString(w, run.Markdown())
		return
	}
	if r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Disposition", "attachment; filename="+run.ID+".json")
	}
	send(w, 200, run)
}
func (c *Console) prometheus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	c.Engine.Touch()
	s := c.Engine.Traffic().Snapshot()
	fmt.Fprintln(w, "# HELP sentinel_window_calls HTTP calls per service over the last four seconds in the current generation.")
	fmt.Fprintln(w, "# TYPE sentinel_window_calls gauge")
	for name, t := range s.Services {
		fmt.Fprintf(w, "sentinel_window_calls{service=%q,result=\"failed\"} %d\nsentinel_window_calls{service=%q,result=\"ok\"} %d\n", name, t.Failed, name, t.Count-t.Failed)
	}
	fmt.Fprintln(w, "# HELP sentinel_window_p95_seconds Observed service p95 duration over the same window.")
	fmt.Fprintln(w, "# TYPE sentinel_window_p95_seconds gauge")
	for name, t := range s.Services {
		fmt.Fprintf(w, "sentinel_window_p95_seconds{service=%q} %.6f\n", name, t.P95/1000)
	}
}
