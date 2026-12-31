// Package incident owns the operator boundary and the durable case record.
// Each state transition publishes an immutable snapshot after an atomic write.
package incident

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"sentinel/internal/investigate"
	"sentinel/internal/lab"
)

type Stage string

const (
	Detecting  Stage = "detecting"
	Planning   Stage = "planning"
	Inspecting Stage = "inspecting"
	Reasoning  Stage = "reasoning"
	Awaiting   Stage = "awaiting"
	Rechecking Stage = "rechecking"
	Applying   Stage = "applying"
	Verifying  Stage = "verifying"
	Resolved   Stage = "resolved"
	Declined   Stage = "declined"
	Escalated  Stage = "escalated"
	Canceled   Stage = "canceled"
)

func (s Stage) valid() bool {
	switch s {
	case Detecting, Planning, Inspecting, Reasoning, Awaiting, Rechecking, Applying, Verifying, Resolved, Declined, Escalated, Canceled:
		return true
	}
	return false
}

type Event struct {
	At     time.Time        `json:"at"`
	Stage  Stage            `json:"stage"`
	Title  string           `json:"title"`
	Detail string           `json:"detail"`
	Tool   investigate.Tool `json:"tool,omitempty"`
}

type Record struct {
	ID       string    `json:"id"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished,omitzero"`
	Stage    Stage     `json:"stage"`
	Title    string    `json:"title"`
	Mode     string    `json:"mode"`
}
type Run struct {
	ID           string               `json:"id"`
	Started      time.Time            `json:"started"`
	Finished     time.Time            `json:"finished,omitzero"`
	Stage        Stage                `json:"stage"`
	Revision     int                  `json:"revision"`
	Scenario     string               `json:"scenario"`
	Mode         string               `json:"mode"`
	Events       []Event              `json:"events"`
	Case         investigate.Case     `json:"case"`
	Finding      *investigate.Finding `json:"finding,omitempty"`
	Approved     bool                 `json:"approved"`
	Applied      lab.Action           `json:"applied,omitempty"`
	Recheck      *Recheck             `json:"recheck,omitempty"`
	Verification *investigate.Window  `json:"verification,omitempty"`
}

type Recheck struct {
	LiveFailures    int        `json:"liveFailures"`
	ControlFailures int        `json:"controlFailures"`
	Action          lab.Action `json:"action,omitempty"`
}

func (r Run) Terminal() bool {
	return r.Stage == Resolved || r.Stage == Escalated || r.Stage == Declined || r.Stage == Canceled
}
func (r Run) Record() Record {
	title := "Checkout deployment"
	if r.Finding != nil {
		title = r.Finding.Title
	}
	return Record{ID: r.ID, Started: r.Started, Finished: r.Finished, Stage: r.Stage, Mode: r.Mode, Title: title}
}
func (r *Run) transition(stage Stage, title, detail string) {
	r.Stage = stage
	r.Revision++
	now := time.Now().UTC()
	r.Events = append(r.Events, Event{At: now, Stage: stage, Title: title, Detail: detail})
	if r.Terminal() {
		r.Finished = now
	}
}

var (
	ErrConflict = errors.New("the incident has changed, refresh before continuing")
	ErrInvalid  = errors.New("unsupported scenario, investigator or decision")
)

type Engine struct {
	mu         sync.Mutex
	work       sync.Mutex
	comparing  sync.Mutex
	store      store
	active     checkpoint
	net        *lab.Lab
	analyst    investigate.Analyst
	traffic    *Monitor
	interval   time.Duration
	until      time.Time
	cancelStep context.CancelFunc
}

func New(dir string, model investigate.Analyst, interval time.Duration) (*Engine, error) {
	s := store{dir}
	c, err := s.load()
	if err != nil {
		return nil, err
	}
	l, err := lab.New()
	if err != nil {
		return nil, err
	}
	e := &Engine{store: s, active: c, net: l, analyst: model, traffic: newMonitor(), interval: interval}
	if c.Run != nil {
		l.Deploy(c.Config)
		if a := c.Run.Applied; a != "" {
			if !c.Run.Approved || c.Run.Finding == nil || a != c.Run.Finding.Action {
				l.Close()
				return nil, errors.New("invalid approved operation in checkpoint")
			}
			if err := l.Apply(a); err != nil {
				l.Close()
				return nil, err
			}
		}
	}
	return e, nil
}
func (e *Engine) Close() { e.net.Close() }
func (e *Engine) Model() string {
	if e.analyst == nil {
		return ""
	}
	return e.analyst.Name()
}
func (e *Engine) Traffic() *Monitor { return e.traffic }
func (e *Engine) Current() *Run {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.active.Run
}
func (e *Engine) Recent() ([]Record, error) { return e.store.recent(e.Current()) }
func (e *Engine) Report(id string) (*Run, error) {
	if r := e.Current(); r != nil && r.ID == id {
		return r, nil
	}
	return e.store.report(id)
}
func (e *Engine) commitLocked(c checkpoint) error {
	if err := e.store.save("active.json", c); err != nil {
		return err
	}
	e.active = c
	return nil
}

// Touch renews a short lease on synthetic traffic. An idle console consumes
// no probes when no one is watching and no workflow needs measurements.
func (e *Engine) Touch() {
	e.mu.Lock()
	e.until = time.Now().Add(10 * time.Second)
	e.mu.Unlock()
}
func (e *Engine) Drive(ctx context.Context) {
	tick := time.NewTicker(e.interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		e.mu.Lock()
		r := e.active.Run
		on := time.Now().Before(e.until) || r != nil && !r.Terminal() && r.Stage != Awaiting
		mark := e.traffic.mark()
		e.mu.Unlock()
		if !on {
			continue
		}
		tr, err := e.net.Probe(ctx, false)
		e.traffic.add(mark, tr, err)
	}
}

func (e *Engine) Start(scenario, mode string) (*Run, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active.Run != nil {
		return nil, ErrConflict
	}
	id := make([]byte, 7)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	fault := lab.Fault(scenario)
	switch fault {
	case "mystery":
		fault = []lab.Fault{lab.Pool, lab.Inventory, lab.Payments, lab.Compound}[int(id[5])%4]
	case lab.Pool, lab.Inventory, lab.Payments, lab.Compound:
	default:
		return nil, ErrInvalid
	}
	if mode != "evidence" && (mode != "model" || e.analyst == nil) {
		return nil, ErrInvalid
	}
	r := &Run{ID: fmt.Sprintf("INC-%X", id[:5]), Started: time.Now().UTC(), Scenario: scenario, Mode: mode}
	r.transition(Detecting, "Checkout "+lab.Candidate+" deployed", "Observing requests on the new release. The previous release remains available for comparison.")
	c := checkpoint{Schema: 1, Run: r, Config: lab.Config{Fault: fault, Variant: int(id[6]) % 3}}
	if err := e.commitLocked(c); err != nil {
		return nil, err
	}
	e.net.Deploy(c.Config)
	e.traffic.boundary()
	return r, nil
}

func (e *Engine) Decide(id string, revision int, decision string, action lab.Action) (*Run, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.active
	old := c.Run
	if old == nil || old.ID != id || old.Revision != revision || old.Stage != Awaiting || old.Finding == nil || action == "" || old.Finding.Action != action {
		return nil, ErrConflict
	}
	r := *old
	switch decision {
	case "approve":
		r.Approved = true
		r.transition(Rechecking, "Operator approved the change", r.Finding.Operation+". Repeating the comparison before execution.")
	case "decline":
		r.transition(Declined, "Operator declined the change", "No remediation ran. The affected network stays available for inspection.")
	default:
		return nil, ErrInvalid
	}
	c.Run = &r
	if err := e.commitLocked(c); err != nil {
		return nil, err
	}
	return &r, nil
}

// Reset is explicit teardown, never a successful recovery. Unfinished cases
// are archived as canceled. It cannot interrupt an approved operation.
func (e *Engine) Reset(id string, revision int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	old := e.active.Run
	if old == nil || old.ID != id || old.Revision != revision || old.Stage == Rechecking || old.Stage == Applying || old.Stage == Verifying {
		return ErrConflict
	}
	r := *old
	if !r.Terminal() {
		r.transition(Canceled, "Sandbox reset", "The operator ended the drill before recovery. No remediation ran.")
	}
	if err := e.store.save(r.ID+".json", archivedRun{Run: &r, Config: &e.active.Config}); err != nil {
		return err
	}
	if err := e.commitLocked(checkpoint{Schema: 1}); err != nil {
		return err
	}
	if e.cancelStep != nil {
		e.cancelStep()
	}
	e.net.Reset()
	e.traffic.boundary()
	return nil
}
