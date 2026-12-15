package ops

import (
	"context"
	"sync"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
)

// AgingRefresh is how long the adaptive thresholds' samples are kept before they are read again:
// they are recomputed at most this often (AG-4).
const AgingRefresh = 10 * time.Minute

// agingCache keeps AG-1's samples: when they were read and over which window. The settings that
// turn them into thresholds (factor, min_samples, the fixed ones) are read at every call, so a
// changed setting moves the markers at once.
type agingCache struct {
	mu      sync.Mutex
	at      time.Time
	window  time.Duration
	samples map[domain.Status]flow.StaySample
}

// staySamples are the completed stays of the last window by status (AG-1), read again when they
// are older than AgingRefresh or were read over another window.
func (c *Core) staySamples(ctx context.Context, window time.Duration) (map[domain.Status]flow.StaySample, error) {
	a := c.aging
	a.mu.Lock()
	defer a.mu.Unlock()
	now := c.now()
	if a.samples != nil && a.window == window && !now.Before(a.at) && now.Sub(a.at) < AgingRefresh {
		return a.samples, nil
	}
	since := now.Add(-window)
	moves, err := c.ports.Events.StatusMoves(ctx, MoveQuery{ExitedSince: since})
	if err != nil {
		return nil, err
	}
	tasks := make([]flow.Task, len(moves))
	for i, m := range moves {
		tasks[i] = flow.Task{Parent: m.Parent, Moves: m.Moves}
	}
	a.samples, a.at, a.window = flow.StaySamples(tasks, since, now), now, window
	return a.samples, nil
}
