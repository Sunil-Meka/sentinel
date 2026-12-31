// Package lab runs the isolated checkout network. Its only peers are its own
// ephemeral loopback listeners. No requests, URLs or credentials come from users.
package lab

import (
	"context"
	"slices"
	"sync"
	"time"

	sdk "go.opentelemetry.io/otel/sdk/trace"
)

// Trace holds one complete request, including the failed leaf when an error
// propagates through several upstream handlers.
type Trace struct {
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
	MS       float64   `json:"ms"`
	Code     int       `json:"code"`
	Version  string    `json:"version"`
	Control  bool      `json:"control,omitempty"`
	Occupied int       `json:"occupied"`
	Limit    int       `json:"limit"`
	Spans    []Span    `json:"spans"`
}

type Span struct {
	ID        string  `json:"id"`
	Parent    string  `json:"parent,omitempty"`
	Service   string  `json:"service"`
	Operation string  `json:"operation"`
	Code      int     `json:"code"`
	Error     string  `json:"error,omitempty"`
	Target    string  `json:"target,omitempty"`
	Offset    float64 `json:"offset"`
	MS        float64 `json:"ms"`
}

// The synchronous exporter makes the full tree available when the gateway
// responds. The cap bounds orphaned spans if a client disconnects mid-request.
type collector struct {
	mu      sync.Mutex
	pending map[string][]sdk.ReadOnlySpan
}

func (c *collector) ExportSpans(_ context.Context, spans []sdk.ReadOnlySpan) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range spans {
		k := s.SpanContext().TraceID().String()
		if len(c.pending) >= 128 && len(c.pending[k]) == 0 {
			for old := range c.pending {
				delete(c.pending, old)
				break
			}
		}
		c.pending[k] = append(c.pending[k], s)
	}
	return nil
}
func (c *collector) Shutdown(context.Context) error { return nil }

func millis(d time.Duration) float64 {
	return float64(d.Round(time.Microsecond)/time.Microsecond) / 1000
}

func (c *collector) take(id string) Trace {
	c.mu.Lock()
	spans := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	t := Trace{ID: id}
	if len(spans) == 0 {
		return t
	}
	slices.SortFunc(spans, func(a, b sdk.ReadOnlySpan) int { return a.StartTime().Compare(b.StartTime()) })
	root := spans[0]
	t.At = root.StartTime().UTC()
	t.MS = millis(root.EndTime().Sub(t.At))
	for _, s := range spans {
		p := Span{ID: s.SpanContext().SpanID().String(), Operation: s.Name(), Offset: millis(s.StartTime().Sub(t.At)), MS: millis(s.EndTime().Sub(s.StartTime()))}
		if s.Parent().IsValid() {
			p.Parent = s.Parent().SpanID().String()
		}
		for _, kv := range s.Attributes() {
			switch kv.Key {
			case "service.name":
				p.Service = kv.Value.AsString()
			case "http.response.status_code":
				p.Code = int(kv.Value.AsInt64())
			case "error.type":
				p.Error = kv.Value.AsString()
			case "peer.service":
				p.Target = kv.Value.AsString()
			case "service.version":
				if p.Service == "checkout" {
					t.Version = kv.Value.AsString()
				}
			case "workers.occupied":
				t.Occupied = int(kv.Value.AsInt64())
			case "workers.limit":
				t.Limit = int(kv.Value.AsInt64())
			}
		}
		t.Spans = append(t.Spans, p)
	}
	t.Code = t.Spans[0].Code
	return t
}
