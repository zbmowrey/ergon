package ops

import (
	"context"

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

// Me reads the caller's own actor: who it is and what it may do (04#3.3). The token's scopes and
// expiry join it with credentials (W2-14).
func (c *Core) Me(ctx context.Context, caller domain.Caller) (domain.Actor, error) {
	return read(ctx, c, caller, OpActorMe, func(ctx context.Context) (domain.Actor, error) {
		return c.ports.Actors.Actor(ctx, caller.ActorID)
	})
}
