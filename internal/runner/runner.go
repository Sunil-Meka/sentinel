// Package runner drives the same checkpoint transitions in process or through
// a Temporal worker. Neither executor gets to choose or change the action.
package runner

import (
	"context"
	"log/slog"
	"time"

	"sentinel/internal/incident"
)

type Driver interface {
	Name() string
	Wake(id string)
	Close()
}

type local struct {
	ctx     context.Context
	cancel  context.CancelFunc
	engine  *incident.Engine
	wake    chan struct{}
	stopped chan struct{}
}

func Local(ctx context.Context, e *incident.Engine) Driver {
	ctx, cancel := context.WithCancel(ctx)
	d := &local{ctx: ctx, cancel: cancel, engine: e, wake: make(chan struct{}, 1), stopped: make(chan struct{})}
	go d.drive()
	d.Wake("")
	return d
}
func (*local) Name() string { return "Local" }
func (d *local) Wake(string) {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}
func (d *local) Close() { d.cancel(); <-d.stopped }
func (d *local) drive() {
	defer close(d.stopped)
	for {
		select {
		case <-d.ctx.Done():
			return
		case <-d.wake:
		}
		r := d.engine.Current()
		if r == nil {
			continue
		}
		for attempts := 0; d.ctx.Err() == nil; {
			state, err := d.engine.Step(d.ctx, r.ID)
			if err != nil {
				if d.ctx.Err() != nil {
					return
				}
				attempts++
				slog.Warn("step failed", "incident", r.ID, "attempt", attempts, "err", err)
				if attempts >= 3 {
					if err := d.engine.Fail(d.ctx, r.ID); err != nil {
						slog.Error("checkpoint failed", "err", err)
					}
					break
				}
				select {
				case <-d.ctx.Done():
					return
				case <-time.After(time.Duration(attempts) * time.Second):
				}
				continue
			}
			if state != incident.Continue {
				break
			}
			attempts = 0
		}
	}
}
