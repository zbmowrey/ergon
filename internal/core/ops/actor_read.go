package ops

import (
	"context"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The reads of actors (02#16.3), on REST and MCP.
const (
	OpActorList = "actor.list"
	OpActorMe   = "actor.me"
)

// ListActors reads every actor, by handle (no credentials, 04#6.2).
func (c *Core) ListActors(ctx context.Context, caller domain.Caller) ([]domain.Actor, error) {
	return read(ctx, c, caller, OpActorList, c.ports.Actors.Actors)
}

// MeAnswer is actor.me's answer (04#3.3): the caller's actor, the credential it called with (nil
// for none) and the capabilities the call may use, its token's scopes applied (04#3.2).
type MeAnswer struct {
	Actor        domain.Actor
	Credential   *domain.Credential
	Capabilities []domain.Capability
}

// Me reads who the caller is and what it may do (04#3.3).
func (c *Core) Me(ctx context.Context, caller domain.Caller) (MeAnswer, error) {
	return read(ctx, c, caller, OpActorMe, func(ctx context.Context) (MeAnswer, error) {
		a, err := c.ports.Actors.Actor(ctx, caller.ActorID)
		if err != nil {
			return MeAnswer{}, err
		}
		me := MeAnswer{Actor: a, Capabilities: a.Capabilities}
		if caller.Scopes != nil {
			me.Capabilities = domain.EffectiveCapabilities(a, caller.Scopes)
		}
		if caller.Credential != uuid.Nil {
			cred, err := c.ports.Credentials.Credential(ctx, caller.Credential)
			if err != nil {
				return MeAnswer{}, err
			}
			me.Credential = &cred
		}
		return me, nil
	})
}
