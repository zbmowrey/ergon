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
		op: OpTaskCreate, in: n, validate: func(int) error { return nil },
		body: func(context.Context, int, time.Time) (int, []effect, error) { return n, nil, nil },
	})
}
