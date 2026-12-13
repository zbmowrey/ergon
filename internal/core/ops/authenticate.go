package ops

import (
	"context"
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// LastUsedEvery is how often a credential's last_used_at is written at most, so a busy token does
// not write on every call (04#3.1).
const LastUsedEvery = time.Minute

// Authenticate is the core's token verifier (MCP-12): the identity a bearer secret speaks as, or
// a *domain.NotAuthenticatedError naming why not. It is not an operation: it runs before the caller
// exists, in the guard REST and MCP share, and writes no event; it moves last_used_at forward at
// most once a minute.
func (c *Core) Authenticate(ctx context.Context, secret string) (domain.Identity, error) {
	if !domain.SecretWellFormed(secret) {
		return domain.Identity{}, &domain.NotAuthenticatedError{Detail: "The bearer token is not an Ergon token."}
	}
	cred, err := c.ports.Credentials.CredentialByHash(ctx, domain.SecretHash(secret))
	switch {
	case errors.Is(err, ErrNotFound):
		return domain.Identity{}, &domain.NotAuthenticatedError{Detail: "The bearer token is not known."}
	case err != nil:
		return domain.Identity{}, err
	}
	now := c.now()
	switch {
	case cred.RevokedAt != nil:
		return domain.Identity{}, &domain.NotAuthenticatedError{Detail: "The bearer token was revoked."}
	case !cred.Live(now):
		return domain.Identity{}, &domain.NotAuthenticatedError{Detail: "The bearer token has expired."}
	}
	a, err := c.ports.Actors.Actor(ctx, cred.Actor)
	switch {
	case err != nil:
		return domain.Identity{}, err
	case a.DisabledAt != nil:
		return domain.Identity{}, &domain.NotAuthenticatedError{Detail: "The bearer token's actor is disabled."}
	}
	if cred.LastUsedAt == nil || now.Sub(*cred.LastUsedAt) >= LastUsedEvery {
		if err := c.ports.Credentials.TouchCredential(ctx, cred.ID, now); err != nil {
			return domain.Identity{}, err
		}
	}
	return domain.Identity{Actor: a.ID, Credential: cred.ID, Scopes: cred.Scopes}, nil
}
