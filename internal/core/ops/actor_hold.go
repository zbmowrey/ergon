package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The operations that hold a borrowed worker and let it go (C-18, 02#16.2): dispatch or admin.
const (
	OpActorHold   = domain.OpActorHold
	OpActorUnhold = domain.OpActorUnhold
)

// ActorHoldInput is what actor.hold and actor.unhold take: the actor's handle and the reason. A hold
// needs one: it is what a refused claim tells the dispatcher (C-18 criterion 1).
type ActorHoldInput struct {
	Handle string  `json:"handle"`
	Reason *string `json:"reason,omitempty"`
}

// HoldActor is actor.hold (C-18): while the hold lasts a claim for the actor is refused actor_held
// and its open attempt is not late. A second hold with the same reason changes nothing (E-2).
func (c *Core) HoldActor(ctx context.Context, caller domain.Caller, in ActorHoldInput) (domain.Actor, error) {
	return write(ctx, c, caller, writeOp[ActorHoldInput, domain.Actor]{
		op: OpActorHold, in: in, validate: checkHold,
		body: func(ctx context.Context, in ActorHoldInput, now time.Time) (domain.Actor, []effect, error) {
			before, err := c.actorByHandle(ctx, in.Handle, true)
			if err != nil {
				return domain.Actor{}, nil, err
			}
			after, changed, err := domain.HoldActor(*before, caller.ActorID, *in.Reason, now)
			if err != nil || !changed {
				return after, nil, err
			}
			return c.putHold(ctx, OpActorHold, *before, after, in.Reason)
		},
	})
}

// UnholdActor is actor.unhold: the actor can claim again. An actor not held stays as it was (E-2).
func (c *Core) UnholdActor(ctx context.Context, caller domain.Caller, in ActorHoldInput) (domain.Actor, error) {
	return write(ctx, c, caller, writeOp[ActorHoldInput, domain.Actor]{
		op: OpActorUnhold, in: in, validate: func(in ActorHoldInput) error { return domain.CheckReason(in.Reason) },
		body: func(ctx context.Context, in ActorHoldInput, _ time.Time) (domain.Actor, []effect, error) {
			before, err := c.actorByHandle(ctx, in.Handle, true)
			if err != nil {
				return domain.Actor{}, nil, err
			}
			after, changed := domain.UnholdActor(*before)
			if !changed {
				return after, nil, nil
			}
			return c.putHold(ctx, OpActorUnhold, *before, after, in.Reason)
		},
	})
}

// putHold stores the actor with its hold changed and returns it with the event of the change.
func (c *Core) putHold(ctx context.Context, op string, before, after domain.Actor, reason *string) (domain.Actor, []effect, error) {
	if err := c.ports.Actors.PutActor(ctx, after); err != nil {
		return domain.Actor{}, nil, err
	}
	e := &domain.Event{Action: op, Entity: domain.EntityActor, EntityID: after.ID, Changes: domain.HoldChanges(before, after), Reason: reason}
	return after, []effect{{event: e}}, nil
}

func checkHold(in ActorHoldInput) error {
	if in.Reason == nil {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the hold is not valid", Fields: []domain.FieldProblem{
			{Field: argReason, Code: domain.FieldRequired, Problem: "is required: why the worker is held (C-18)"},
		}}
	}
	if err := domain.CheckReason(in.Reason); err != nil {
		return err
	}
	return domain.CheckHeldReason(*in.Reason)
}
