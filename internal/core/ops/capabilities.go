package ops

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Capabilities is what caller may use now: step 2 of the pipeline (02#3) without an operation.
// Its actor's capabilities, narrowed by its token's scopes when the token has any (04#3.2); an
// unknown or disabled actor may use none. MCP's tools/list shows only the tools these allow
// (MCP-05); authorize still decides every call.
func (c *Core) Capabilities(ctx context.Context, caller domain.Caller) ([]domain.Capability, error) {
	if caller.ActorID == uuid.Nil {
		return []domain.Capability{}, nil
	}
	a, err := c.ports.Actors.Actor(ctx, caller.ActorID)
	switch {
	case errors.Is(err, ErrNotFound):
		return []domain.Capability{}, nil
	case err != nil:
		return nil, err
	case a.DisabledAt != nil:
		return []domain.Capability{}, nil
	case caller.Scopes == nil:
		return slices.Clone(a.Capabilities), nil
	}
	return domain.EffectiveCapabilities(a, caller.Scopes), nil
}

// Allows is step 2's capability rule for a caller that may use caps: it holds the capability the
// operation needs or its Also, or the operation lists relay, needs admin and the caller may relay, which
// stands in for admin on_behalf_of the owner (A-3).
func (e Entry) Allows(caps []domain.Capability) bool {
	return slices.Contains(caps, e.Needs) || (e.Also != "" && slices.Contains(caps, e.Also)) ||
		(e.Relay && e.Needs == domain.CapAdmin && slices.Contains(caps, domain.CapRelay))
}
