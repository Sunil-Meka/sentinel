package lab

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const (
	Stable    = "v2.4.0"
	Candidate = "v2.4.1"
)

type Fault string

const (
	Healthy   Fault = "healthy"
	Pool      Fault = "pool"
	Payments  Fault = "payments"
	Inventory Fault = "inventory"
	Compound  Fault = "compound"
)

type Action string

const (
	Rollback Action = "rollback"
	Failover Action = "failover"
	Drain    Action = "drain"
)

// Config is private to the injector. Varying the size and timing prevents
// the evaluator from relying on one exact number of errors or milliseconds.
type Config struct {
	Fault   Fault
	Variant int
}

type deployment struct {
	version string
	slots   chan struct{}
	leak    bool
}

type network struct {
	release     *deployment
	control     *deployment
	primaryDown bool
	standby     bool
	slowB       bool
	drained     bool
	variant     int
	calls       atomic.Uint64
	shadow      atomic.Uint64
}

type Lab struct {
	// Hold this lock for an entire gateway request. Deployment swaps therefore
	// never split a trace across two topologies. Handlers receive the same
	// generation through the atomic pointer, without recursively locking.
	gate      sync.RWMutex
	current   atomic.Pointer[network]
	servers   []*http.Server
	endpoints map[string]string
	key       string
	client    *http.Client
	provider  *sdk.TracerProvider
	spans     *collector
	ledger    atomic.Uint64
}

func New() (*Lab, error) {
	key := make([]byte, 24)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	c := &collector{pending: make(map[string][]sdk.ReadOnlySpan)}
	l := &Lab{
		key: hex.EncodeToString(key), spans: c,
		provider:  sdk.NewTracerProvider(sdk.WithSyncer(c)),
		endpoints: make(map[string]string),
		client:    &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 8, IdleConnTimeout: 30 * time.Second}, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	l.Reset()
	for _, name := range []string{"gateway", "checkout", "inventory", "payments", "ledger"} {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			l.Close()
			return nil, err
		}
		s := &http.Server{Handler: l.handler(name), ReadHeaderTimeout: 2 * time.Second, IdleTimeout: 35 * time.Second, MaxHeaderBytes: 8192}
		l.servers = append(l.servers, s)
		l.endpoints[name] = "http://" + ln.Addr().String()
		go func() { _ = s.Serve(ln) }()
	}
	return l, nil
}

func (l *Lab) Close() {
	l.gate.Lock()
	defer l.gate.Unlock()
	for _, s := range l.servers {
		_ = s.Close()
	}
	l.client.CloseIdleConnections()
	_ = l.provider.Shutdown(context.Background())
}

func (l *Lab) Reset() { l.Deploy(Config{Fault: Healthy}) }
func (l *Lab) Deploy(config Config) {
	l.gate.Lock()
	defer l.gate.Unlock()
	variant := config.Variant % 3
	if variant < 0 {
		variant = 0
	}
	n := &network{variant: variant}
	n.release = &deployment{version: Candidate, slots: make(chan struct{}, 6+variant), leak: config.Fault == Pool}
	n.control = &deployment{version: Stable, slots: make(chan struct{}, 6+variant)}
	if config.Fault == Healthy {
		n.release.version = Stable
	}
	n.primaryDown = config.Fault == Payments || config.Fault == Compound
	n.slowB = config.Fault == Inventory || config.Fault == Compound
	l.current.Store(n)
}

// Apply selects an absolute target. A replay is harmless, and an unrelated
// action does not clear the injected failure.
func (l *Lab) Apply(a Action) error {
	l.gate.Lock()
	defer l.gate.Unlock()
	// Copy all mutable route values to a new generation. Old handlers that
	// outlive a timed-out client keep their original routing.
	prev := l.current.Load()
	n := &network{release: prev.release, control: prev.control, variant: prev.variant, primaryDown: prev.primaryDown, standby: prev.standby, slowB: prev.slowB, drained: prev.drained}
	switch a {
	case Rollback:
		n.release = &deployment{version: Stable, slots: make(chan struct{}, cap(n.control.slots))}
	case Failover:
		n.standby = true
	case Drain:
		n.drained = true
	default:
		return fmt.Errorf("unknown sandbox action %q", a)
	}
	l.current.Store(n)
	return nil
}

func (l *Lab) Probe(ctx context.Context, control bool) (Trace, error) {
	l.gate.RLock()
	defer l.gate.RUnlock()
	h, _, err := l.request(ctx, "gateway", "/checkout", control)
	if err != nil {
		return Trace{}, err
	}
	t := l.spans.take(h.Get("X-Trace-ID"))
	if len(t.Spans) < 2 || t.Version == "" {
		return Trace{}, errors.New("incomplete checkout trace")
	}
	t.Control = control
	return t, nil
}

func (l *Lab) request(ctx context.Context, svc, path string, control bool) (http.Header, int, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", l.endpoints[svc]+path, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("X-Lab-Key", l.key)
	if control {
		req.Header.Set("X-Control", "1")
	}
	propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := l.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return resp.Header, resp.StatusCode, err
}

type result struct {
	status int
	fault  string
	target string
}

func (l *Lab) handler(svc string) http.Handler {
	tracer := l.provider.Tracer("sentinel/checkout")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Lab-Key") != l.key || r.Method != "POST" {
			http.NotFound(w, r)
			return
		}
		n := l.current.Load()
		// A local synthetic acquirer sits behind the payments service.
		if svc == "payments" && (r.URL.Path == "/primary" || r.URL.Path == "/standby") {
			if n.primaryDown && r.URL.Path == "/primary" {
				w.WriteHeader(503)
			} else {
				w.WriteHeader(204)
			}
			return
		}
		ctx := propagation.TraceContext{}.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		ctx, s := tracer.Start(ctx, "POST "+r.URL.Path, trace.WithSpanKind(trace.SpanKindServer), trace.WithAttributes(attribute.String("service.name", svc)))
		outcome := l.work(ctx, n, svc, r.Header.Get("X-Control") == "1", s)
		s.SetAttributes(attribute.Int("http.response.status_code", outcome.status))
		if outcome.fault != "" {
			s.SetAttributes(attribute.String("error.type", outcome.fault))
		}
		if outcome.target != "" {
			s.SetAttributes(attribute.String("peer.service", outcome.target))
		}
		if outcome.status >= 500 {
			s.SetStatus(codes.Error, outcome.fault)
		}
		s.End()
		w.Header().Set("X-Trace-ID", s.SpanContext().TraceID().String())
		w.WriteHeader(outcome.status)
	})
}

func (l *Lab) work(ctx context.Context, n *network, svc string, control bool, span trace.Span) result {
	call := func(name, path string) result {
		_, status, err := l.request(ctx, name, path, control)
		if err != nil {
			return result{502, "transport_error", name}
		}
		return result{status: status}
	}
	ok := result{status: 204}
	switch svc {
	case "gateway":
		time.Sleep(time.Millisecond)
		return call("checkout", "/checkout")
	case "checkout":
		d := n.release
		if control {
			d = n.control
		}
		span.SetAttributes(attribute.String("service.version", d.version), attribute.Int("workers.limit", cap(d.slots)))
		defer func() { span.SetAttributes(attribute.Int("workers.occupied", len(d.slots))) }()
		select {
		case d.slots <- struct{}{}:
			if !d.leak {
				defer func() { <-d.slots }()
			}
		default:
			return result{503, "workers_exhausted", ""}
		}
		time.Sleep(2 * time.Millisecond)
		if inv := call("inventory", "/reserve"); inv.status >= 400 {
			return inv
		}
		return call("payments", "/charge")
	case "inventory":
		seq := &n.calls
		if control {
			seq = &n.shadow
		}
		index := seq.Add(1)
		target := "replica-a"
		if !n.drained && index%2 == 0 {
			target = "replica-b"
		}
		duration := time.Duration(3+index%5) * time.Millisecond
		if n.slowB && target == "replica-b" {
			duration = time.Duration(140+10*n.variant) * time.Millisecond
		}
		budget, cancel := context.WithTimeout(ctx, time.Duration(65+5*n.variant)*time.Millisecond)
		defer cancel()
		select {
		case <-budget.Done():
			return result{504, "reservation_deadline", target}
		case <-time.After(duration):
		}
		out := call("ledger", "/reservations")
		out.target = target
		return out
	case "payments":
		time.Sleep(time.Duration(5+n.calls.Load()%7) * time.Millisecond)
		target := "primary"
		if n.standby {
			target = "standby"
		}
		if charge := call("payments", "/"+target); charge.status >= 400 {
			if charge.fault != "" {
				return charge
			}
			return result{502, "acquirer_unavailable", target}
		}
		out := call("ledger", "/charges")
		out.target = target
		return out
	case "ledger":
		// Count writes instead of retaining any customer or payment data.
		l.ledger.Add(1)
		time.Sleep(2 * time.Millisecond)
		return ok
	}
	return result{500, "unknown_service", ""}
}
