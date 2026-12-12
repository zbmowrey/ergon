package ops

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// write runs one write operation in the pipeline's order (docs/01-architecture.md section 6):
//
//  1. the adapter has built the caller record (an argument, never read from the context);
//  2. the capability check against the catalogue entry;
//  3. validation by pure functions in domain;
//  4. the unit of work: body reads, decides and writes, and names the signals to send;
//  5. commit, by the unit of work;
//  6. after the commit, the signals go to the signals port, once.
//
// The unit of work may run body more than once (a deadlock retry, PL-3); only the run that
// committed decides the result and the signals. Idempotency (4.1), the task-row lock (4.2) and
// the audit event (4.5) arrive with the task tables in phase 2.
// writeOp names what one write operation does: its catalogue name, its input, the pure
// validation of that input, and the body that decides inside the unit of work.
type writeOp[I, O any] struct {
	op       string
	in       I
	validate func(I) error
	body     func(ctx context.Context, in I) (O, []Signal, error)
}

func write[I, O any](ctx context.Context, c *Core, caller domain.Caller, w writeOp[I, O]) (O, error) {
	var zero O
	if err := c.authorize(caller, w.op); err != nil {
		return zero, err
	}
	in, body := w.in, w.body
	if err := w.validate(in); err != nil {
		return zero, err
	}
	var (
		out     O
		signals []Signal
	)
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		o, s, err := body(ctx, in)
		if err != nil {
			return err
		}
		out, signals = o, s
		return nil
	})
	if err != nil {
		return zero, err
	}
	if len(signals) > 0 {
		c.ports.Signals.Committed(ctx, signals)
	}
	return out, nil
}

// read runs one read operation: the capability check, then the read. Rule PL-1 (several
// queries in one read-only transaction) arrives with the first read that needs more than one
// query; a single query already describes one moment.
func read[O any](ctx context.Context, c *Core, caller domain.Caller, op string, fn func(ctx context.Context) (O, error)) (O, error) {
	var zero O
	if err := c.authorize(caller, op); err != nil {
		return zero, err
	}
	return fn(ctx)
}

// authorize is step 2. Phase 1 has no actors table: a caller with no actor is refused, any
// other caller may run the probe. Capabilities per entry arrive with S-02 in phase 2.
func (c *Core) authorize(caller domain.Caller, op string) error {
	if _, ok := entry(op); !ok {
		return fmt.Errorf("ops: operation %q is not in the catalogue", op)
	}
	if caller.ActorID == uuid.Nil {
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: op + " needs a known actor"}
	}
	return nil
}
