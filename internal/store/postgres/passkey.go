package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.PasskeyStore = (*Store)(nil)

// PutPasskey writes a new passkey, or the counter, last use and removal of a stored one.
func (s *Store) PutPasskey(ctx context.Context, k domain.Passkey) error {
	return s.q(ctx).PutPasskey(ctx, sqlcdb.PutPasskeyParams{
		ID: k.ID, Name: k.Name, CredentialID: k.CredentialID, PublicKey: k.PublicKey, SignCount: k.SignCount,
		CreatedAt: k.CreatedAt, LastUsedAt: ntime(k.LastUsedAt), RemovedAt: ntime(k.RemovedAt),
	})
}

// Passkeys reads every passkey, oldest first, and locks them.
func (s *Store) Passkeys(ctx context.Context) ([]domain.Passkey, error) {
	rows, err := s.q(ctx).LockPasskeys(ctx)
	out := make([]domain.Passkey, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.Passkey{
			ID: r.ID, Name: r.Name, CredentialID: r.CredentialID, PublicKey: r.PublicKey, SignCount: r.SignCount,
			CreatedAt: r.CreatedAt.UTC(), LastUsedAt: ptime(r.LastUsedAt), RemovedAt: ptime(r.RemovedAt),
		})
	}
	return out, err
}

// InsertPasskeyChallenge stores a new challenge.
func (s *Store) InsertPasskeyChallenge(ctx context.Context, c domain.PasskeyChallenge) error {
	return s.q(ctx).InsertPasskeyChallenge(ctx, sqlcdb.InsertPasskeyChallengeParams{
		Challenge: c.Challenge, Nonce: c.Nonce, Op: c.Op, EntityID: nuuid(c.Entity), CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt,
	})
}

// PasskeyChallenge reads one challenge and locks it, or returns ops.ErrNotFound.
func (s *Store) PasskeyChallenge(ctx context.Context, challenge []byte) (domain.PasskeyChallenge, error) {
	r, err := s.q(ctx).LockPasskeyChallenge(ctx, challenge)
	if errors.Is(err, sql.ErrNoRows) {
		err = ops.ErrNotFound
	}
	if err != nil {
		return domain.PasskeyChallenge{}, err
	}
	return domain.PasskeyChallenge{
		Challenge: r.Challenge, Nonce: r.Nonce, Op: r.Op, Entity: puuid(r.EntityID), CreatedAt: r.CreatedAt.UTC(),
		ExpiresAt: r.ExpiresAt.UTC(), UsedAt: ptime(r.UsedAt), PasskeyID: puuid(r.PasskeyID),
	}, nil
}

// UsePasskeyChallenge marks the challenge used, once.
func (s *Store) UsePasskeyChallenge(ctx context.Context, challenge []byte, passkey uuid.UUID, now time.Time) error {
	n, err := s.q(ctx).UsePasskeyChallenge(ctx, sqlcdb.UsePasskeyChallengeParams{Challenge: challenge, UsedAt: ntime(&now), PasskeyID: nuuid(&passkey)})
	if err == nil && n == 0 {
		err = ops.ErrNotFound
	}
	return err
}

// DropPasskeyChallenges deletes unused challenges.
func (s *Store) DropPasskeyChallenges(ctx context.Context, op string, until time.Time) error {
	return s.q(ctx).DropPasskeyChallenges(ctx, sqlcdb.DropPasskeyChallengesParams{Op: op, Until: until})
}
