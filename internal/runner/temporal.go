package runner

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	temporallog "go.temporal.io/sdk/log"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"sentinel/internal/incident"
)

const (
	queue   = "sentinel-checkout-v1"
	signal  = "operator-update"
	advance = "AdvanceIncident"
	fail    = "StopIncident"
)

// Drill contains no I/O or wall-clock reads. Signals only prompt a reread of
// durable state. No Temporal payload can supply an action or grant approval.
func Drill(ctx workflow.Context, id string) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 90 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, MaximumAttempts: 3, BackoffCoefficient: 2},
	})
	updates := workflow.GetSignalChannel(ctx, signal)
	// SignalWithStart also enqueues the initial wake-up. Coalesce all updates
	// that precede this read, including a reset while a tool was still running.
	drain := func() {
		var token string
		for updates.ReceiveAsync(&token) {
		}
	}
	for {
		drain()
		var state incident.Result
		if err := workflow.ExecuteActivity(ctx, advance, id).Get(ctx, &state); err != nil {
			_ = workflow.ExecuteActivity(ctx, fail, id).Get(ctx, nil)
			return err
		}
		switch state {
		case incident.Done:
			drain()
			return nil
		case incident.Wait:
			// Also wake periodically to close the gap between a committed operator
			// decision and a crash before its signal could be delivered.
			var token string
			if _, more := updates.ReceiveWithTimeout(ctx, time.Minute, &token); !more {
				return nil
			}
		}
	}
}

type temporalDriver struct {
	ctx     context.Context
	cancel  context.CancelFunc
	c       client.Client
	w       worker.Worker
	engine  *incident.Engine
	updates chan string
	done    chan struct{}
}

func Temporal(parent context.Context, e *incident.Engine, port int) (Driver, error) {
	dial, cancelDial := context.WithTimeout(parent, 6*time.Second)
	defer cancelDial()
	c, err := client.DialContext(dial, client.Options{Logger: temporallog.NewStructuredLogger(slog.Default()), HostPort: fmt.Sprintf("127.0.0.1:%d", port)})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	w := worker.New(c, queue, worker.Options{BackgroundActivityContext: ctx, WorkerStopTimeout: 2 * time.Second})
	w.RegisterWorkflow(Drill)
	w.RegisterActivityWithOptions(e.Step, activity.RegisterOptions{Name: advance})
	w.RegisterActivityWithOptions(e.Fail, activity.RegisterOptions{Name: fail})
	if err := w.Start(); err != nil {
		cancel()
		c.Close()
		return nil, err
	}
	d := &temporalDriver{ctx: ctx, cancel: cancel, c: c, w: w, engine: e, updates: make(chan string, 16), done: make(chan struct{})}
	go d.listen()
	if r := e.Current(); r != nil && !r.Terminal() {
		d.Wake(r.ID)
	}
	return d, nil
}
func (*temporalDriver) Name() string { return "Temporal" }
func (d *temporalDriver) Wake(id string) {
	select {
	case d.updates <- id:
	case <-d.ctx.Done():
	}
}
func (d *temporalDriver) Close() { d.cancel(); <-d.done; d.w.Stop(); d.c.Close() }
func (d *temporalDriver) listen() {
	defer close(d.done)
	for {
		select {
		case <-d.ctx.Done():
			return
		case id := <-d.updates:
			d.notify(id)
		}
	}
}
func (d *temporalDriver) notify(id string) {
	for d.ctx.Err() == nil {
		ctx, cancel := context.WithTimeout(d.ctx, 5*time.Second)
		r := d.engine.Current()
		wid := "checkout-" + id
		if r == nil || r.ID != id || r.Terminal() {
			// A terminal workflow may already have completed.
			_ = d.c.SignalWorkflow(ctx, wid, "", signal, id)
			cancel()
			return
		}
		_, err := d.c.SignalWithStartWorkflow(ctx, wid, signal, id, client.StartWorkflowOptions{ID: wid, TaskQueue: queue}, Drill, id)
		cancel()
		if err == nil {
			return
		}
		slog.Warn("retrying Temporal delivery", "incident", id, "err", err)
		select {
		case <-d.ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
