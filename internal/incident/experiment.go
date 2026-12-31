package incident

import (
	"context"
	"errors"
	"time"

	"sentinel/internal/experiment"
	"sentinel/internal/lab"
)

// archivedRun adds the original conditions to the private on-disk record.
// Older files containing only a Run remain readable. Only Run is exported.
type archivedRun struct {
	*Run
	Config *lab.Config `json:"_conditions,omitempty"`
}

var ErrComparing = errors.New("another comparison is running, try again shortly")

// Compare explicitly runs a separate experiment. Only the original fault
// configuration crosses over, never the active deployment or model verdict.
func (e *Engine) Compare(ctx context.Context, id string) (experiment.Comparison, error) {
	var empty experiment.Comparison
	if !e.comparing.TryLock() {
		return empty, ErrComparing
	}
	defer e.comparing.Unlock()
	e.mu.Lock()
	c := e.active
	e.mu.Unlock()
	if c.Run == nil || c.Run.ID != id {
		archived, err := e.store.archive(id)
		if err != nil {
			return empty, err
		}
		if archived.Config == nil {
			return empty, ErrConflict
		}
		c.Run, c.Config = archived.Run, *archived.Config
	}
	if c.Run.Finding == nil || (c.Run.Stage != Awaiting && !c.Run.Terminal()) || c.Run.Stage == Canceled {
		return empty, ErrConflict
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return experiment.Compare(ctx, c.Config)
}
