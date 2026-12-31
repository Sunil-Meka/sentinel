// Package experiment tests alternative changes on disposable copies of a
// drill. It receives only the original injector configuration. It cannot
// inspect or modify the operator's checkout network or approval record.
package experiment

import (
	"context"
	"sync"
	"time"

	"sentinel/internal/investigate"
	"sentinel/internal/lab"
)

type Counts struct {
	Total  int `json:"total"`
	Failed int `json:"failed"`
}

type Branch struct {
	Action lab.Action         `json:"action"`
	Start  Counts             `json:"start"`
	Sample investigate.Window `json:"sample"`
}

type Comparison struct {
	Started  time.Time `json:"started"`
	Branches []Branch  `json:"branches"`
}

func Compare(ctx context.Context, config lab.Config) (Comparison, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	c := Comparison{Started: time.Now().UTC(), Branches: []Branch{
		{}, {Action: lab.Rollback}, {Action: lab.Failover}, {Action: lab.Drain},
	}}
	var wg sync.WaitGroup
	for i := range c.Branches {
		wg.Go(func() {
			if err := c.Branches[i].measure(ctx, config); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return Comparison{}, err
	}
	return c, nil
}

func (b *Branch) measure(ctx context.Context, config lab.Config) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	sandbox, err := lab.New()
	if err != nil {
		return err
	}
	defer sandbox.Close()
	sandbox.Deploy(config)

	// Reproduce the incident first. An immediate test against a cold pool
	// would miss the worker leak on the first several requests.
	before, err := investigate.Collect(ctx, sandbox.Probe, false, investigate.CurrentSize)
	if err != nil {
		return err
	}
	w := investigate.Summarize(before)
	b.Start = Counts{Total: w.Total, Failed: w.Failed}
	if b.Action != "" {
		if err := sandbox.Apply(b.Action); err != nil {
			return err
		}
	}
	after, err := investigate.Collect(ctx, sandbox.Probe, false, investigate.VerifySize)
	if err != nil {
		return err
	}
	b.Sample = investigate.Summarize(after)
	return nil
}
