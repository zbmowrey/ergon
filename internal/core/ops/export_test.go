package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// NoChange runs, through the pipeline, a write whose body changes nothing and answers n: the
// shape every later operation's no-op takes (E-2), testable before such an operation exists.
func NoChange(ctx context.Context, c *Core, caller domain.Caller, n int) (int, error) {
	return write(ctx, c, caller, writeOp[int, int]{
		op: OpProbeWrite, in: n, validate: func(int) error { return nil },
		body: func(context.Context, int, time.Time) (int, []effect, error) { return n, nil, nil },
	})
}

// Record runs, through the pipeline, a write whose body files task (when it is not nil) and
// records e about it: the events-last step (4.5) before an operation of the catalogue uses it.
func Record(ctx context.Context, c *Core, caller domain.Caller, e domain.Event, task *domain.Task) (*domain.Task, error) {
	return write(ctx, c, caller, writeOp[domain.Event, *domain.Task]{
		op: OpProbeWrite, in: e, validate: func(domain.Event) error { return nil },
		body: func(ctx context.Context, e domain.Event, _ time.Time) (*domain.Task, []effect, error) {
			if task != nil {
				if err := c.ports.Tasks.InsertTask(ctx, *task); err != nil {
					return nil, nil, err
				}
			}
			return task, []effect{{event: &e, task: task}}, nil
		},
	})
}
