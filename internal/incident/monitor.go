package incident

import (
	"context"
	"errors"
	"sync"
	"time"

	"sentinel/internal/investigate"
	"sentinel/internal/lab"
)

const retention = 900

type Request struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Code    int       `json:"code"`
	MS      float64   `json:"ms"`
	Version string    `json:"version"`
	Source  string    `json:"source,omitempty"`
}

type Link struct {
	Count  int `json:"count"`
	Failed int `json:"failed"`
}
type Stats struct {
	Sources int     `json:"sources,omitempty"`
	Count   int     `json:"count"`
	Failed  int     `json:"failed"`
	P95     float64 `json:"p95"`
	TraceID string  `json:"traceId,omitempty"`
}
type Point struct {
	Time int64 `json:"time"`
	Stats
}
type Metrics struct {
	At         time.Time         `json:"at"`
	Services   map[string]*Stats `json:"services"`
	Links      map[string]*Link  `json:"links"`
	Series     []Point           `json:"series"`
	Requests   []Request         `json:"requests"`
	Version    string            `json:"version"`
	Occupied   int               `json:"occupied"`
	Limit      int               `json:"limit"`
	Progress   int               `json:"progress"`
	ProbeError bool              `json:"probeError"`
}

type Monitor struct {
	mu sync.Mutex
	// A generation boundary separates traffic before/after deployment and fix.
	// Previous generations remain visible on the chart, never in a decision.
	generation uint64
	first      uint64
	total      uint64
	traces     [retention]lab.Trace
	changed    chan struct{}
	probeError bool
}

func newMonitor() *Monitor { return &Monitor{changed: make(chan struct{})} }
func (m *Monitor) signal() {
	close(m.changed)
	m.changed = make(chan struct{})
}
func (m *Monitor) boundary() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.generation++
	m.first = m.total
	m.signal()
}
func (m *Monitor) mark() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.generation
}
func (m *Monitor) add(mark uint64, t lab.Trace, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mark != m.generation {
		return
	}
	m.probeError = err != nil
	if err != nil {
		return
	}
	m.traces[m.total%retention] = t
	m.total++
	m.signal()
}

// sample waits for n requests from one generation. Drive sends them
// serially. Check the oldest start time to exclude a request that was
// already in flight when the operator approved the operation.
func (m *Monitor) sample(ctx context.Context, n int, since time.Time) ([]lab.Trace, error) {
	if n < 1 || n > retention {
		return nil, errors.New("sample size outside the trace buffer")
	}
	m.mu.Lock()
	mark := m.generation
	for {
		if mark != m.generation {
			m.mu.Unlock()
			return nil, errors.New("network changed during sampling")
		}
		if m.total-m.first >= uint64(n) && !m.traces[(m.total-uint64(n))%retention].At.Before(since) {
			a := make([]lab.Trace, n)
			for i := range a {
				a[i] = m.traces[(m.total-uint64(n)+uint64(i))%retention]
			}
			m.mu.Unlock()
			return a, nil
		}
		next := m.changed
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-next:
		}
		m.mu.Lock()
	}
}

func (m *Monitor) Trace(id string) (lab.Trace, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := uint64(0); i < min(m.total, uint64(retention)); i++ {
		t := m.traces[(m.total-1-i)%retention]
		if t.ID == id {
			return t, true
		}
	}
	return lab.Trace{}, false
}

// Keep the in-progress second and sixty completed bins.
const Horizon = 61

func (m *Monitor) Snapshot() Metrics {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	metrics := Metrics{At: now, Services: map[string]*Stats{}, Links: map[string]*Link{}, Series: make([]Point, Horizon), Requests: []Request{}, Progress: int(m.total - m.first), ProbeError: m.probeError}
	byService := map[string][]float64{}
	var durations [Horizon][]float64
	for i := range metrics.Series {
		metrics.Series[i].Time = now.Unix() - int64(Horizon-1-i)
	}
	for i := uint64(0); i < min(m.total, uint64(retention)); i++ {
		idx := m.total - 1 - i
		t := m.traces[idx%retention]
		j := int(t.At.Unix()-now.Unix()) + Horizon - 1
		if j < 0 {
			break
		}
		if j >= Horizon {
			continue
		}
		point := &metrics.Series[j]
		if point.Count == 0 || t.Code >= 500 && point.Failed == 0 {
			point.TraceID = t.ID
		}
		point.Count++
		if t.Code >= 500 {
			point.Failed++
		}
		durations[j] = append(durations[j], t.MS)
		recent := idx >= m.first && now.Sub(t.At) < 4*time.Second
		if i == 0 && recent {
			metrics.Version = t.Version
			metrics.Limit = t.Limit
			metrics.Occupied = t.Occupied
		}
		if !recent && i >= 30 {
			continue
		}
		req := Request{ID: t.ID, At: t.At, MS: t.MS, Code: t.Code, Version: t.Version}
		for i, s := range t.Spans {
			if s.Error != "" {
				req.Source = s.Service
			}
			if !recent {
				continue
			}
			name := s.Service
			if metrics.Services[name] == nil {
				metrics.Services[name] = &Stats{TraceID: t.ID}
			}
			st := metrics.Services[name]
			st.Count++
			if s.Error != "" {
				st.Sources++
			}
			// Use parent IDs, not just overlapping service activity. Both inventory
			// and payments call the same ledger, but may stop independently.
			if s.Parent != "" {
				for _, parent := range t.Spans[:i] {
					if parent.ID != s.Parent {
						continue
					}
					edge := parent.Service + "/" + name
					if metrics.Links[edge] == nil {
						metrics.Links[edge] = &Link{}
					}
					link := metrics.Links[edge]
					link.Count++
					if s.Code >= 500 {
						link.Failed++
					}
					break
				}
			}
			if s.Code >= 500 {
				if st.Failed == 0 {
					st.TraceID = t.ID
				}
				st.Failed++
			}
			byService[name] = append(byService[name], s.MS)
		}
		if i < 30 {
			metrics.Requests = append(metrics.Requests, req)
		}
	}
	for name, ms := range byService {
		metrics.Services[name].P95 = investigate.P95(ms)
	}
	for i, ms := range durations {
		metrics.Series[i].P95 = investigate.P95(ms)
	}
	return metrics
}
