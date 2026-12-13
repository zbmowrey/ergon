package ops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The credential family (04#3.1, 02#16): on REST and the dashboard only (F-04, MCP-16).
//
//nolint:gosec // G101: the names of operations, not credentials
const (
	OpCredentialIssue  = "credential.issue"
	OpCredentialList   = "credential.list"
	OpCredentialRevoke = "credential.revoke"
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

// IssueOwnerToken is the bootstrap of 04#3.1: the owner's first token, with every scope. It is
// refused while the owner holds a live credential, so it never mints a second one (decision
// W2-14e); every other token is issued with credential.issue. Its name carries the time, so an
// expired one, which keeps its name until revoked, does not block the next (W2-14b).
func (c *Core) IssueOwnerToken(ctx context.Context, caller domain.Caller) (CredentialIssued, error) {
	owner := domain.OwnerActorID()
	held, err := c.ports.Credentials.Credentials(ctx, &owner)
	if err != nil {
		return CredentialIssued{}, err
	}
	if slices.ContainsFunc(held, func(h domain.Credential) bool { return h.Live(c.now()) }) {
		return CredentialIssued{}, &domain.RefusalError{
			Code: domain.CodeDuplicate, Detail: "the owner holds a live credential already; issue more over the API (POST /api/v1/credentials)",
		}
	}
	return c.IssueCredential(ctx, caller, CredentialIssueInput{Credential: domain.CredentialIssue{
		Actor: domain.OwnerHandle, Name: "owner bootstrap " + c.now().Format(time.DateTime), Scopes: domain.AllCapabilities(),
	}})
}

// liveNameFree refuses a second credential with one name of one actor among those not revoked,
// expired ones included, as the database's index does (decision W2-14b).
func (c *Core) liveNameFree(ctx context.Context, cred domain.Credential) error {
	held, err := c.ports.Credentials.Credentials(ctx, &cred.Actor)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(held, func(h domain.Credential) bool { return h.RevokedAt == nil && h.Name == cred.Name }) {
		return &domain.RefusalError{Code: domain.CodeDuplicate, Detail: "the actor holds a credential named " + cred.Name + " that is not revoked"}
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

// CredentialRevokeInput is what credential.revoke takes: the credential and why (required).
type CredentialRevokeInput struct {
	ID     uuid.UUID `json:"id"`
	Reason string    `json:"reason"`
}

// RevokeCredential revokes a credential: the next call with it is refused, and its row stays
// (S-02 criterion 2). An admin revokes any; anyone else only its own. Revoked already is no
// change (E-2).
func (c *Core) RevokeCredential(ctx context.Context, caller domain.Caller, in CredentialRevokeInput) (domain.Credential, error) {
	return write(ctx, c, caller, writeOp[CredentialRevokeInput, domain.Credential]{
		op: OpCredentialRevoke, in: in,
		validate: func(in CredentialRevokeInput) error {
			if strings.TrimSpace(in.Reason) == "" {
				return &domain.RefusalError{
					Code: domain.CodeValidationFailed, Detail: "a revocation needs a reason",
					Fields: []domain.FieldProblem{{Field: "reason", Code: domain.FieldRequired, Problem: "is required"}},
				}
			}
			return domain.CheckReason(&in.Reason)
		},
		body: func(ctx context.Context, in CredentialRevokeInput, now time.Time) (domain.Credential, []effect, error) {
			before, err := c.ports.Credentials.Credential(ctx, in.ID)
			if errors.Is(err, ErrNotFound) {
				return domain.Credential{}, nil, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityCredential, Detail: "no credential " + in.ID.String()}
			} else if err != nil {
				return domain.Credential{}, nil, err
			}
			if admin, err := c.callerCan(ctx, caller, domain.CapAdmin); err != nil || (!admin && before.Actor != caller.ActorID) {
				return domain.Credential{}, nil, errors.Join(err, &domain.RefusalError{
					Code: domain.CodeForbidden, Capability: domain.CapAdmin, Detail: "revoking another actor's credential needs the admin capability",
				})
			}
			after, changed := domain.RevokeCredential(before, caller.ActorID, in.Reason, now)
			if !changed {
				return after, nil, nil
			}
			if err := c.ports.Credentials.PutCredential(ctx, after); err != nil {
				return domain.Credential{}, nil, err
			}
			e := &domain.Event{
				Action: OpCredentialRevoke, Entity: domain.EntityCredential, EntityID: after.ID,
				Changes: domain.CredentialChanges(&before, after), Reason: &in.Reason,
			}
			return after, []effect{{event: e}}, nil
		},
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
