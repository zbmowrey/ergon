package ops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// IdempotencyRetention is how long a key is remembered after its call (IK-7). After that the
// same key is a new call, and the housekeeping tick deletes the record (PruneIdempotency).
const IdempotencyRetention = 24 * time.Hour

// idempotencyKeyMax is the longest key a caller may send (IK-2).
const idempotencyKeyMax = 200

// ErrIdempotencyInFlight answers a write whose key a call that is still running holds (IK-5).
// It is not a refusal of 02#16.4: the adapters answer it with 409 idempotency_in_progress and
// Retry-After, and the client sends the same call again.
var ErrIdempotencyInFlight = errors.New("ops: a call with this idempotency key is still running")

// markReplay notes on the caller that its answer came from the key's record (decision W2-25a).
func markReplay(caller domain.Caller) {
	if caller.Replayed != nil {
		*caller.Replayed = true
	}
}

// writeOp names what one write operation does: its catalogue name, its input, the pure
// validation of that input, and the body that decides and writes inside the unit of work, at
// the time the run of the unit took from the clock (its events carry the same time).
type writeOp[I, O any] struct {
	op       string
	in       I
	validate func(I) error
	// snapshot adds receipt data that depends on the assigned event sequence.
	snapshot func(context.Context, *O) error
	body     func(ctx context.Context, in I, now time.Time) (O, []effect, error)
}

// effect is one thing a body did that the pipeline records after it: an event, which is written
// last with its seq, about task (the row as it now is, which takes the seq as its
// last_event_seq).
type effect struct {
	event *domain.Event
	task  *domain.Task
	// beat is a signal with no event (06#4.3, RT-04): the task a heartbeat brought from late to live.
	beat *domain.Task
}

// write runs one write operation in the pipeline's order (docs/01-architecture.md section 6):
//
//  1. the adapter has built the caller record (an argument, never read from the context);
//  2. the capability check against the catalogue entry;
//  3. validation by pure functions in domain;
//  4. the unit of work: the idempotency key is checked first (a replay ends the unit there);
//     then body locks, decides by the pure rules and writes the rows; then the events are
//     written last, each with its seq (AR-08), and with them the answer to replay;
//  5. commit, by the unit of work;
//  6. after the commit, the signals of the committed events go to the signals port, once.
//
// A refusal by body rolls its unit back, so nothing it touched has changed (OP-3); only the
// idempotency record of the refusal is kept, in a unit of its own, since a refusal is final for
// its key (IK-6). The unit of work may run its function more than once (a deadlock retry,
// PL-3); only the run that committed decides the answer and the signals.
func write[I, O any](ctx context.Context, c *Core, caller domain.Caller, w writeOp[I, O]) (O, error) {
	var zero O
	if err := c.authorize(ctx, caller, w.op); err != nil {
		return zero, err
	}
	if err := w.validate(w.in); err != nil {
		return zero, err
	}
	if err := checkStorable(w.in); err != nil {
		return zero, err
	}
	key, err := keyOf(caller, w)
	if err != nil {
		return zero, err
	}
	var r run[O]
	err = c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		r = run[O]{key: key}
		return runUnit(ctx, c, caller, w, &r)
	})
	switch {
	case r.refused && key != nil:
		return keepRefusal[O](ctx, c, caller, *key, err)
	case err != nil:
		return zero, err
	case r.replay != nil:
		markReplay(caller)
		return replayed[O](r.replay)
	}
	if len(r.signals) > 0 {
		c.ports.Signals.Committed(ctx, r.signals)
	}
	return r.out, nil
}

// run is one run of a write's unit of work: the call's key, and what the run decided (the answer
// and the signals to send, or the stored answer to replay, or that body refused).
type run[O any] struct {
	key     *idemKey
	out     O
	signals []Signal
	replay  []byte
	refused bool
}

// runUnit is step 4, inside the unit of work: the key, the body, the events, the answer kept.
func runUnit[I, O any](ctx context.Context, c *Core, caller domain.Caller, w writeOp[I, O], r *run[O]) error {
	if r.key != nil {
		stored, err := c.recall(ctx, *r.key)
		if err != nil || stored != nil {
			r.replay = stored
			return err
		}
	}
	now := c.now()
	out, effects, err := w.body(ctx, w.in, now)
	if err != nil {
		_, r.refused = domain.RefusalOf(err)
		return err
	}
	signals, err := c.record(ctx, caller, effects, now)
	if err != nil {
		return err
	}
	if w.snapshot != nil {
		if err := w.snapshot(ctx, &out); err != nil {
			return err
		}
	}
	if r.key != nil {
		if err := c.remember(ctx, *r.key, answer{Value: out}); err != nil {
			return err
		}
	}
	r.out, r.signals = out, signals
	return nil
}

// record writes the events of a body's effects, last in the unit (4.5): each takes the caller's
// fields, the run's time, a new id and the next seq, and the task it is about takes that seq. It returns the
// signals to send after the commit, one per event (E-8).
func (c *Core) record(ctx context.Context, caller domain.Caller, effects []effect, now time.Time) ([]Signal, error) {
	var signals []Signal
	for _, e := range effects {
		if e.event == nil {
			signals = append(signals, Signal{TaskID: &e.beat.ID, Action: OpAttemptHeartbeat, TaskVersion: &e.beat.Version})
			continue
		}
		ev := e.event
		ev.ID, ev.OccurredAt = c.ports.IDs.New(), now
		ev.Actor, ev.Surface = caller.ActorID, caller.Surface
		ev.RequestID, ev.IdempotencyKey = text(caller.RequestID), text(caller.IdempotencyKey)
		ev.SessionRef, ev.WorkerLabel = text(caller.SessionRef), text(caller.WorkerLabel)
		if caller.OnBehalfOf != "" { // checked in step 2: the owner (A-3)
			owner := domain.OwnerActorID()
			ev.OnBehalfOf = &owner
		}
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

// idemKey is a call's idempotency key with what it is compared by: the operation and a
// fingerprint of the input (IK-3, IK-4).
type idemKey struct {
	actor       uuid.UUID
	key, op     string
	fingerprint [32]byte
}

// keyOf is the call's key, or nil when the caller sent none. The fingerprint is a SHA-256 of
// the operation and the input as JSON, so the same call over REST or MCP has the same one
// (decision W2-11b).
func keyOf[I, O any](caller domain.Caller, w writeOp[I, O]) (*idemKey, error) {
	k := caller.IdempotencyKey
	if k == "" {
		return nil, nil //nolint:nilnil // no key is not an error: the call is simply not remembered
	}
	if len(k) > idempotencyKeyMax || strings.ContainsFunc(k, func(r rune) bool { return r < 0x20 || r > 0x7e }) {
		return nil, &domain.RefusalError{
			Code: domain.CodeValidationFailed, Detail: "the idempotency key is not valid",
			Fields: []domain.FieldProblem{{Field: "idempotency_key", Code: domain.FieldMalformed, Problem: "must be 1 to 200 printable ASCII characters"}},
		}
	}
	in, err := json.Marshal(w.in)
	if err != nil {
		return nil, fmt.Errorf("ops: fingerprint of %s: %w", w.op, err)
	}
	return &idemKey{actor: caller.ActorID, key: k, op: w.op, fingerprint: sha256.Sum256(append([]byte(w.op+"\x00"), in...))}, nil
}

// recall is step 4.1: it takes the key's lock without waiting, then returns the stored answer
// of the same call, or nil when the key is new or older than IdempotencyRetention. The key used
// for another call is the refusal idempotency_conflict.
func (c *Core) recall(ctx context.Context, k idemKey) ([]byte, error) {
	locked, err := c.ports.Idempotency.TryLockIdempotencyKey(ctx, k.actor, k.key)
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, ErrIdempotencyInFlight
	}
	r, err := c.ports.Idempotency.IdempotencyRecord(ctx, k.actor, k.key)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case c.now().Sub(r.CreatedAt) >= IdempotencyRetention:
		return nil, nil
	case r.Operation != k.op || r.Fingerprint != k.fingerprint:
		return nil, &domain.RefusalError{
			Code: domain.CodeIdempotencyConflict, Detail: "the idempotency key was used for a call with different content",
		}
	}
	return r.Answer, nil
}

// answer is what an idempotency record replays: the operation's answer, or its refusal.
type answer struct {
	Value   any                  `json:"value,omitempty"`
	Refusal *domain.RefusalError `json:"refusal,omitempty"`
}

func (c *Core) remember(ctx context.Context, k idemKey, a answer) error {
	b, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("ops: the answer of %s has no JSON form: %w", k.op, err)
	}
	return c.ports.Idempotency.PutIdempotencyRecord(ctx, IdempotencyRecord{
		Actor: k.actor, Key: k.key, Operation: k.op, Fingerprint: k.fingerprint, Answer: b, CreatedAt: c.now(),
	})
}

// keepRefusal stores a body's refusal as the key's answer, in a unit of its own once the
// refused unit has rolled back. A call with the same key that committed in between wins: its
// answer is replayed instead.
func keepRefusal[O any](ctx context.Context, c *Core, caller domain.Caller, k idemKey, refusal error) (O, error) {
	var (
		zero   O
		stored []byte
	)
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		s, err := c.recall(ctx, k)
		if err != nil || s != nil {
			stored = s
			return err
		}
		r, _ := domain.RefusalOf(refusal)
		return c.remember(ctx, k, answer{Refusal: r})
	})
	switch {
	case err != nil:
		return zero, err
	case stored != nil:
		markReplay(caller)
		return replayed[O](stored)
	}
	return zero, refusal
}

// replayed decodes a stored answer: the value, or the refusal as an error.
func replayed[O any](stored []byte) (O, error) {
	var a struct {
		Value   O                    `json:"value"`
		Refusal *domain.RefusalError `json:"refusal"`
	}
	if err := json.Unmarshal(stored, &a); err != nil {
		var zero O
		return zero, fmt.Errorf("ops: a stored answer does not decode: %w", err)
	}
	if a.Refusal != nil {
		return a.Value, a.Refusal
	}
	return a.Value, nil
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
	if err := c.authorize(ctx, caller, op); err != nil {
		return zero, err
	}
	return fn(ctx)
}

// authorize is step 2 (02#3): the caller's actor must exist, not be disabled, and hold the
// capability the catalogue entry needs; the refusal names it. Its session context must fit the
// events. A token's scopes narrow the actor's capabilities (04#3.2).
func (c *Core) authorize(ctx context.Context, caller domain.Caller, op string) error {
	e, ok := entry(op)
	if !ok {
		return fmt.Errorf("ops: operation %q is not in the catalogue", op)
	}
	if caller.ActorID == uuid.Nil {
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: op + " needs a known actor"}
	}
	a, err := c.ports.Actors.Actor(ctx, caller.ActorID)
	switch {
	case errors.Is(err, ErrNotFound):
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: op + " needs a known actor"}
	case err != nil:
		return err
	case a.DisabledAt != nil:
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: "actor " + a.Handle + " is disabled"}
	}
	may := func(c domain.Capability) bool {
		return a.Can(c) && (caller.Scopes == nil || slices.Contains(caller.Scopes, c))
	}
	relaying, err := checkRelay(e, caller, may)
	switch {
	case err != nil:
		return err
	case relaying && e.Needs == domain.CapAdmin:
		// relay on_behalf_of the owner stands in for admin (A-3, Q-5): the owner decides
	case lets(e.Also, may):
		// the operation decides by the row (Entry.Also)
	case !a.Can(e.Needs):
		return &domain.RefusalError{Code: domain.CodeForbidden, Capability: e.Needs, Detail: op + " needs the " + string(e.Needs) + " capability"}
	case !may(e.Needs):
		return &domain.RefusalError{Code: domain.CodeForbidden, Capability: e.Needs, Detail: op + " needs the " + string(e.Needs) + " scope, which the token lacks"}
	}
	return domain.CheckSession(caller)
}

// lets reports whether a second capability (Entry.Also) lets the caller through step 2.
func lets(also domain.Capability, may func(domain.Capability) bool) bool {
	return also != "" && may(also)
}

// checkRelay is rule A-3 and OP-8 for a call on_behalf_of someone: only to an operation that lists
// relay, only for the owner, and only by a caller that may use relay. It reports whether the call
// relays.
func checkRelay(e Entry, caller domain.Caller, may func(domain.Capability) bool) (bool, error) {
	if caller.OnBehalfOf == "" {
		return false, nil
	}
	field := func(problem string) error {
		return &domain.RefusalError{
			Code: domain.CodeValidationFailed, Detail: "on_behalf_of is not accepted here",
			Fields: []domain.FieldProblem{{Field: "on_behalf_of", Code: domain.FieldNotAllowed, Problem: problem}},
		}
	}
	switch {
	case !e.Relay:
		return false, field(e.Name + " does not take on_behalf_of (OP-8)")
	case caller.OnBehalfOf != domain.OwnerHandle:
		return false, field("must be the owner's handle, " + domain.OwnerHandle + ": nobody speaks for anyone else (A-3)")
	case !may(domain.CapRelay):
		return false, &domain.RefusalError{Code: domain.CodeForbidden, Capability: domain.CapRelay, Detail: e.Name + " on_behalf_of the owner needs the relay capability"}
	}
	return true, nil
}
