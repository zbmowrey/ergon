package ops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The set-up writes on actors (02#3, 02#16.2): admin only, on REST and the dashboard (MCP-16).
const (
	OpActorSave    = "actor.save"
	OpActorDisable = "actor.disable"
)

// ActorSaveInput is what actor.save takes: the actor's fields, keyed by handle, and the reason.
type ActorSaveInput struct {
	Actor  domain.ActorSave `json:"actor"`
	Reason *string          `json:"reason,omitempty"`
}

// ActorSaved is actor.save's answer: the actor as stored, and whether the call created it.
type ActorSaved struct {
	Actor   domain.Actor
	Created bool
}

// SaveActor creates the actor with the handle, or changes it; no change writes no event (E-2).
func (c *Core) SaveActor(ctx context.Context, caller domain.Caller, in ActorSaveInput) (ActorSaved, error) {
	return write(ctx, c, caller, writeOp[ActorSaveInput, ActorSaved]{
		op: OpActorSave, in: in,
		validate: func(in ActorSaveInput) error {
			return errors.Join(domain.CheckActorSave(in.Actor), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in ActorSaveInput, now time.Time) (ActorSaved, []effect, error) {
			before, err := c.actorByHandle(ctx, in.Actor.Handle, false)
			if err != nil {
				return ActorSaved{}, nil, err
			}
			after, err := domain.SaveActor(before, in.Actor, c.ports.IDs.New(), now)
			if err != nil {
				return ActorSaved{}, nil, err
			}
			changes := domain.ActorChanges(before, after)
			if len(changes) == 0 {
				return ActorSaved{Actor: after}, nil, nil
			}
			if err := c.ports.Actors.PutActor(ctx, after); err != nil {
				return ActorSaved{}, nil, err
			}
			e := &domain.Event{Action: OpActorSave, Entity: domain.EntityActor, EntityID: after.ID, Changes: changes, Reason: in.Reason}
			return ActorSaved{Actor: after, Created: before == nil}, []effect{{event: e}}, nil
		},
	})
}

// ActorDisableInput is what actor.disable takes: the actor's handle and the reason.
type ActorDisableInput struct {
	Handle string  `json:"handle"`
	Reason *string `json:"reason,omitempty"`
}

// DisableActor sets disabled_at: the actor can no longer call Ergon and its events stay (S-32).
func (c *Core) DisableActor(ctx context.Context, caller domain.Caller, in ActorDisableInput) (domain.Actor, error) {
	return write(ctx, c, caller, writeOp[ActorDisableInput, domain.Actor]{
		op: OpActorDisable, in: in,
		validate: func(in ActorDisableInput) error { return domain.CheckReason(in.Reason) },
		body: func(ctx context.Context, in ActorDisableInput, now time.Time) (domain.Actor, []effect, error) {
			before, err := c.actorByHandle(ctx, in.Handle, true)
			if err != nil {
				return domain.Actor{}, nil, err
			}
			after, changed, err := domain.DisableActor(*before, now)
			if err != nil || !changed {
				return after, nil, err
			}
			if err := c.ports.Actors.PutActor(ctx, after); err != nil {
				return domain.Actor{}, nil, err
			}
			e := &domain.Event{
				Action: OpActorDisable, Entity: domain.EntityActor, EntityID: after.ID,
				Changes: domain.ActorChanges(before, after), Reason: in.Reason,
			}
			return after, []effect{{event: e}}, nil
		},
	})
}

// actorByHandle reads the actor with the handle: nil if none, or not_found when it must exist.
func (c *Core) actorByHandle(ctx context.Context, handle string, must bool) (*domain.Actor, error) {
	a, err := c.ports.Actors.ActorByHandle(ctx, handle)
	switch {
	case errors.Is(err, ErrNotFound) && must:
		return nil, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityActor, Detail: fmt.Sprintf("no actor %q", handle)}
	case errors.Is(err, ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &a, nil
}
