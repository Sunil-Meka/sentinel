// Package investigate takes measured telemetry, never a fault identifier.
// The investigator can inspect a sample and request stable-release probes.
// It has no reference to the deployment controller.
package investigate

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"sentinel/internal/lab"
)

const (
	CurrentSize = 20
	ControlSize = 8
	VerifySize  = 24
)

type Probe func(context.Context, bool) (lab.Trace, error)

// Collect requests serially so the comparison cannot create a burst that
// exhausts an otherwise healthy worker pool.
func Collect(ctx context.Context, probe Probe, control bool, n int) ([]lab.Trace, error) {
	traces := make([]lab.Trace, 0, n)
	for range n {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t, err := probe(ctx, control)
		if err != nil {
			return nil, err
		}
		traces = append(traces, t)
	}
	return traces, nil
}

type Signal struct {
	Service string `json:"service"`
	Error   string `json:"error"`
	Target  string `json:"target,omitempty"`
	Count   int    `json:"count"`
	Code    int    `json:"code"`
}

// Window keeps one original trace per failure signature and one passing
// trace. The totals cover the whole sample, including omitted duplicates.
type Window struct {
	Version  string      `json:"version"`
	Total    int         `json:"total"`
	Failed   int         `json:"failed"`
	Full     int         `json:"full"`
	Occupied int         `json:"occupied"`
	Limit    int         `json:"limit"`
	P95      float64     `json:"p95"`
	Codes    []int       `json:"codes"`
	Signals  []Signal    `json:"signals"`
	Examples []lab.Trace `json:"examples"`
}

func (w Window) Rate() int {
	if w.Total == 0 {
		return 0
	}
	return int(math.Round(100 * float64(w.Failed) / float64(w.Total)))
}

func P95(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[int(math.Ceil(.95*float64(len(values))))-1]
}

func Summarize(traces []lab.Trace) Window {
	w := Window{Signals: []Signal{}, Examples: []lab.Trace{}}
	var ok *lab.Trace
	samples := make([]float64, 0, len(traces))
	var seen = map[Signal]int{}
	for i := range traces {
		t := &traces[i]
		if i == 0 {
			w.Version = t.Version
		} else if t.Version != w.Version {
			w.Version = "mixed"
		}
		w.Total++
		w.Codes = append(w.Codes, t.Code)
		w.Occupied = t.Occupied
		w.Limit = t.Limit
		samples = append(samples, t.MS)
		if t.Code >= 200 && t.Code < 300 {
			ok = t
			continue
		}
		w.Failed++
		if t.Limit > 0 && t.Occupied == t.Limit {
			w.Full++
		}
		signal := Signal{Service: "unknown", Error: "unattributed", Code: t.Code}
		// Record the deepest attributed failure, not the gateway's propagated code.
		for _, s := range t.Spans {
			if s.Error != "" && s.Code >= 500 {
				signal = Signal{Service: s.Service, Error: s.Error, Target: s.Target, Code: s.Code}
			}
		}
		idx, exists := seen[signal]
		if !exists {
			idx = len(w.Signals)
			seen[signal] = idx
			w.Signals = append(w.Signals, signal)
			w.Examples = append(w.Examples, *t)
		}
		w.Signals[idx].Count++
	}
	if ok != nil {
		w.Examples = append(w.Examples, *ok)
	}
	w.P95 = P95(samples)
	return w
}

type Tool string

const (
	TraceFailures  Tool = "trace_failures"
	CheckWorkers   Tool = "check_workers"
	CompareRelease Tool = "compare_release"
)

type Evidence struct {
	Tool   Tool   `json:"tool"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type Case struct {
	Live     Window     `json:"live"`
	Control  Window     `json:"control"`
	Evidence []Evidence `json:"evidence"`
	First    Tool       `json:"first,omitempty"`
	Model    string     `json:"model,omitempty"`
	Warning  string     `json:"warning,omitempty"`
}

func (c Case) NextTool() Tool {
	for _, tool := range []Tool{c.First, TraceFailures, CheckWorkers, CompareRelease} {
		if tool != "" && !slices.ContainsFunc(c.Evidence, func(e Evidence) bool { return e.Tool == tool }) {
			return tool
		}
	}
	return ""
}

// Inspect executes one bounded, read-only tool. Evidence is appended in
// execution order, including the model's first choice.
func (c *Case) Inspect(ctx context.Context, probe Probe) error {
	tool := c.NextTool()
	w := c.Live
	e := Evidence{Tool: tool}
	switch tool {
	case TraceFailures:
		e.Title = "Trace the failed requests"
		e.Detail = "All sampled requests succeeded."
		if w.Failed > 0 {
			e.Detail = ""
		}
		for i, s := range w.Signals {
			if i > 0 {
				e.Detail += " "
			}
			e.Detail += fmt.Sprintf("%d × HTTP %d at %s", s.Count, s.Code, s.Service)
			if s.Target != "" {
				e.Detail += " (" + s.Target + ")"
			}
			e.Detail += " · " + s.Error + "."
		}
	case CheckWorkers:
		e.Title = "Inspect checkout workers"
		e.Detail = fmt.Sprintf("%d of %d slots in use at the end of the sample. %d failed requests saw a full pool.", w.Occupied, w.Limit, w.Full)
	case CompareRelease:
		traces, err := Collect(ctx, probe, true, ControlSize)
		if err != nil {
			return err
		}
		c.Control = Summarize(traces)
		e.Title = "Test the previous release"
		e.Detail = fmt.Sprintf("%d of %d probes failed on %s with the same downstream services.", c.Control.Failed, c.Control.Total, c.Control.Version)
	default:
		return errors.New("no eligible investigation tool")
	}
	c.Evidence = append(c.Evidence, e)
	return nil
}
