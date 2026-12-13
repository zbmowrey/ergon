package ops

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The credential family (04#3.1, 02#16): on REST and the dashboard only (F-04, MCP-16).
//
//nolint:gosec // G101: the names of operations, not credentials
const (
	OpCredentialIssue = "credential.issue"
	OpCredentialList  = "credential.list"
)

// CredentialIssueInput is what credential.issue takes: the credential's fields and the reason.
type CredentialIssueInput struct {
	Credential domain.CredentialIssue `json:"credential"`
	Reason     *string                `json:"reason,omitempty"`
}

// CredentialIssued is credential.issue's answer: the credential and its secret. The secret is
// shown once: an idempotent replay of the call answers the credential without it, since the
// replay's record keeps no secret (decision W2-14c).
type CredentialIssued struct {
	Credential domain.Credential
	Secret     string `json:"-"`
}

// IssueCredential issues a credential for an actor and returns its secret once (S-02).
func (c *Core) IssueCredential(ctx context.Context, caller domain.Caller, in CredentialIssueInput) (CredentialIssued, error) {
	return write(ctx, c, caller, writeOp[CredentialIssueInput, CredentialIssued]{
		op: OpCredentialIssue, in: in,
		validate: func(in CredentialIssueInput) error {
			return errors.Join(domain.CheckCredentialIssue(in.Credential), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in CredentialIssueInput, now time.Time) (CredentialIssued, []effect, error) {
			a, err := c.actorByHandle(ctx, in.Credential.Actor, true)
			if err != nil {
				return CredentialIssued{}, nil, err
			}
			secret := domain.NewSecret(c.ports.Secrets.Random())
			cred, err := domain.IssueCredential(*a, in.Credential, domain.Issue{ID: c.ports.IDs.New(), Secret: secret, By: caller.ActorID, At: now})
			if err != nil {
				return CredentialIssued{}, nil, err
			}
			if err := c.liveNameFree(ctx, cred); err != nil {
				return CredentialIssued{}, nil, err
			}
			if err := c.ports.Credentials.PutCredential(ctx, cred); err != nil {
				return CredentialIssued{}, nil, err
			}
			e := &domain.Event{
				Action: OpCredentialIssue, Entity: domain.EntityCredential, EntityID: cred.ID,
				Changes: domain.CredentialChanges(nil, cred), Reason: in.Reason,
			}
			return CredentialIssued{Credential: cred, Secret: secret}, []effect{{event: e}}, nil
		},
	})
}

// liveNameFree refuses a second live credential with one name of one actor (decision W2-14b).
func (c *Core) liveNameFree(ctx context.Context, cred domain.Credential) error {
	held, err := c.ports.Credentials.Credentials(ctx, &cred.Actor)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(held, func(h domain.Credential) bool { return h.RevokedAt == nil && h.Name == cred.Name }) {
		return &domain.RefusalError{Code: domain.CodeDuplicate, Detail: "the actor holds a live credential named " + cred.Name}
	}
	return nil
}

// ListCredentials reads the credentials newest first, without secrets: every one for an admin,
// the caller's own for anyone else (04#3.1).
func (c *Core) ListCredentials(ctx context.Context, caller domain.Caller) ([]domain.Credential, error) {
	return read(ctx, c, caller, OpCredentialList, func(ctx context.Context) ([]domain.Credential, error) {
		admin, err := c.callerCan(ctx, caller, domain.CapAdmin)
		switch {
		case err != nil:
			return nil, err
		case admin:
			return c.ports.Credentials.Credentials(ctx, nil)
		}
		return c.ports.Credentials.Credentials(ctx, &caller.ActorID)
	})
}

// callerCan says whether the caller may use capability cap: its actor holds it and, with a
// token, the token's scopes do too (04#3.2).
func (c *Core) callerCan(ctx context.Context, caller domain.Caller, cp domain.Capability) (bool, error) {
	a, err := c.ports.Actors.Actor(ctx, caller.ActorID)
	if err != nil {
		return false, err
	}
	return a.Can(cp) && (caller.Scopes == nil || slices.Contains(caller.Scopes, cp)), nil
}
