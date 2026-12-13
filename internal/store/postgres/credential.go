package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/pgarray"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.CredentialStore = (*Store)(nil)

// Credential reads one credential by id, or returns ops.ErrNotFound.
func (s *Store) Credential(ctx context.Context, id uuid.UUID) (domain.Credential, error) {
	return credentialOrNotFound(s.q(ctx).GetCredential(ctx, id))
}

// CredentialByHash reads the credential whose secret has the hash, or returns ops.ErrNotFound.
func (s *Store) CredentialByHash(ctx context.Context, secretHash string) (domain.Credential, error) {
	return credentialOrNotFound(s.q(ctx).GetCredentialByHash(ctx, secretHash))
}

// Credentials reads every credential, or the actor's, newest first.
func (s *Store) Credentials(ctx context.Context, actor *uuid.UUID) ([]domain.Credential, error) {
	rows, err := s.q(ctx).ListCredentials(ctx, nuuid(actor))
	if err != nil {
		return nil, err
	}
	out := make([]domain.Credential, 0, len(rows))
	for _, r := range rows {
		out = append(out, credentialOf(r))
	}
	return out, nil
}

// PutCredential writes a new credential, or the last use and revocation of the stored one.
func (s *Store) PutCredential(ctx context.Context, c domain.Credential) error {
	scopes := make(pgarray.Text, 0, len(c.Scopes))
	for _, x := range c.Scopes {
		scopes = append(scopes, string(x))
	}
	return s.q(ctx).PutCredential(ctx, sqlcdb.PutCredentialParams{
		ID: c.ID, Actor: c.Actor, Name: c.Name, Scopes: scopes, Prefix: c.Prefix, SecretHash: c.SecretHash,
		CreatedAt: c.CreatedAt, CreatedBy: c.CreatedBy, ExpiresAt: c.ExpiresAt, LastUsedAt: ntime(c.LastUsedAt),
		RevokedAt: ntime(c.RevokedAt), RevokedBy: nuuid(c.RevokedBy), RevokeReason: nstr(c.RevokeReason),
	})
}

// TouchCredential moves last_used_at forward to at.
func (s *Store) TouchCredential(ctx context.Context, id uuid.UUID, at time.Time) error {
	return s.q(ctx).TouchCredential(ctx, sqlcdb.TouchCredentialParams{ID: id, LastUsedAt: ntime(&at)})
}

func credentialOrNotFound(r sqlcdb.Credential, err error) (domain.Credential, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Credential{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Credential{}, err
	}
	return credentialOf(r), nil
}

// credentialOf is the credential a row holds, times in UTC.
func credentialOf(r sqlcdb.Credential) domain.Credential {
	scopes := make([]domain.Capability, 0, len(r.Scopes))
	for _, x := range r.Scopes {
		scopes = append(scopes, domain.Capability(x))
	}
	return domain.Credential{
		ID: r.ID, Actor: r.Actor, Name: r.Name, Scopes: scopes, Prefix: r.Prefix, SecretHash: r.SecretHash,
		CreatedAt: r.CreatedAt.UTC(), CreatedBy: r.CreatedBy, ExpiresAt: r.ExpiresAt.UTC(), LastUsedAt: ptime(r.LastUsedAt),
		RevokedAt: ptime(r.RevokedAt), RevokedBy: puuid(r.RevokedBy), RevokeReason: pstr[string](r.RevokeReason),
	}
}
