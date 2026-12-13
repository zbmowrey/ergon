package ops

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// writeOp names what one write operation does: its catalogue name, its input, the pure
// validation of that input, and the body that decides and writes inside the unit of work, at
// the time the run of the unit took from the clock (its events carry the same time).
type writeOp[I, O any] struct {
	op       string
	in       I
	validate func(I) error
	body     func(ctx context.Context, in I, now time.Time) (O, []effect, error)
}

// effect is one thing a body did that the pipeline records after it: an event, which is written
// last with its seq, about task (the row as it now is, which takes the seq as its
// last_event_seq); or, for the probe alone, a signal that no event backs.
type effect struct {
	event *domain.Event
	task  *domain.Task
	probe *Signal
}

// write runs one write operation in the pipeline's order (docs/01-architecture.md section 6):
//
//  1. the adapter has built the caller record (an argument, never read from the context);
//  2. the capability check against the catalogue entry;
//  3. validation by pure functions in domain;
//  4. the unit of work: body locks, decides by the pure rules and writes the rows; then the
//     events are written last, each with its seq (AR-08);
//  5. commit, by the unit of work;
//  6. after the commit, the signals of the committed events go to the signals port, once.
//
// A refusal by body rolls its unit back, so nothing it touched has changed (OP-3). The unit of
// work may run its function more than once (a deadlock retry, PL-3); only the run that committed
// decides the answer and the signals. Idempotency (4.1) arrives with the next change of W2-11.
func write[I, O any](ctx context.Context, c *Core, caller domain.Caller, w writeOp[I, O]) (O, error) {
	var zero O
	if err := c.authorize(caller, w.op); err != nil {
		return zero, err
	}
	if err := w.validate(w.in); err != nil {
		return zero, err
	}
	var (
		out     O
		signals []Signal
	)
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		now := c.now()
		o, effects, err := w.body(ctx, w.in, now)
		if err != nil {
			return err
		}
		s, err := c.record(ctx, caller, effects, now)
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

// record writes the events of a body's effects, last in the unit (4.5): each takes the caller's
// fields, the run's time, a new id and the next seq, and the task it is about takes that seq. It returns the
// signals to send after the commit, one per event (E-8).
func (c *Core) record(ctx context.Context, caller domain.Caller, effects []effect, now time.Time) ([]Signal, error) {
	var signals []Signal
	for _, e := range effects {
		if e.probe != nil {
			signals = append(signals, *e.probe)
			continue
		}
		ev := e.event
		ev.ID, ev.OccurredAt = c.ports.IDs.New(), now
		ev.Actor, ev.Surface = caller.ActorID, caller.Surface
		ev.RequestID, ev.IdempotencyKey = text(caller.RequestID), text(caller.IdempotencyKey)
		if e.task != nil {
			id, version := e.task.ID, e.task.Version
			ev.TaskID, ev.TaskVersion = &id, &version
		}
		seq, err := c.ports.Events.AppendEvent(ctx, *ev)
		if err != nil {
			return nil, err
		}
		ev.Seq = seq
		if e.task != nil {
			e.task.LastEventSeq = seq
		}
		signals = append(signals, SignalOf(*ev))
	}
	return signals, nil
}

func text(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// read runs one read operation: the capability check, then the read. Rule PL-1 (several
// queries in one read-only transaction) arrives with task.bundle; until then a read that needs
// one moment gets it from its query order (event.list reads the high-water seq first and no
// event above it; decision W2-11e).
func read[O any](ctx context.Context, c *Core, caller domain.Caller, op string, fn func(ctx context.Context) (O, error)) (O, error) {
	var zero O
	if err := c.authorize(caller, op); err != nil {
		return zero, err
	}
	return fn(ctx)
}

// authorize is step 2. Until actors and capabilities (S-02, W2-13 and W2-14), a caller with no
// actor is refused and any other caller may run any operation of the catalogue.
func (c *Core) authorize(caller domain.Caller, op string) error {
	if _, ok := entry(op); !ok {
		return fmt.Errorf("ops: operation %q is not in the catalogue", op)
	}
	if caller.ActorID == uuid.Nil {
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: op + " needs a known actor"}
	}
	return nil
}
