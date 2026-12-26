package memory

import (
	"bytes"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var _ ops.PasskeyStore = (*Store)(nil)

// PutPasskey keeps a new passkey, or the counter, last use and removal of a kept one. Another
// passkey with the same credential is refused, as the database's index does.
func (s *Store) PutPasskey(_ context.Context, k domain.Passkey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.rows.passkeys, func(o domain.Passkey) bool { return o.ID == k.ID }); i >= 0 {
		old := &s.rows.passkeys[i]
		old.SignCount, old.LastUsedAt, old.RemovedAt = k.SignCount, k.LastUsedAt, k.RemovedAt
		return nil
	}
	if slices.ContainsFunc(s.rows.passkeys, func(o domain.Passkey) bool { return bytes.Equal(o.CredentialID, k.CredentialID) }) {
		return ErrDuplicate
	}
	s.rows.passkeys = append(s.rows.passkeys, k)
	return nil
}

// Passkeys returns every passkey, oldest first.
func (s *Store) Passkeys(_ context.Context) ([]domain.Passkey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.rows.passkeys), nil
}

// InsertPasskeyChallenge keeps a new challenge.
func (s *Store) InsertPasskeyChallenge(_ context.Context, c domain.PasskeyChallenge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.challenge(c.Challenge) != nil {
		return ErrDuplicate
	}
	s.rows.challenges = append(s.rows.challenges, c)
	return nil
}

// PasskeyChallenge returns one challenge, or ops.ErrNotFound.
func (s *Store) PasskeyChallenge(_ context.Context, challenge []byte) (domain.PasskeyChallenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.challenge(challenge); c != nil {
		return *c, nil
	}
	return domain.PasskeyChallenge{}, ops.ErrNotFound
}

// UsePasskeyChallenge marks the challenge used, once.
func (s *Store) UsePasskeyChallenge(_ context.Context, challenge []byte, passkey uuid.UUID, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.challenge(challenge)
	if c == nil || c.UsedAt != nil {
		return ops.ErrNotFound
	}
	c.UsedAt, c.PasskeyID = &now, &passkey
	return nil
}

// DropPasskeyChallenges deletes the unused challenges of op that end at until or before.
func (s *Store) DropPasskeyChallenges(_ context.Context, op string, until time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows.challenges = slices.DeleteFunc(slices.Clone(s.rows.challenges), func(c domain.PasskeyChallenge) bool {
		return c.UsedAt == nil && c.Op == op && !c.ExpiresAt.After(until)
	})
	return nil
}

// challenge finds a kept challenge; the caller holds the lock.
func (s *Store) challenge(challenge []byte) *domain.PasskeyChallenge {
	i := slices.IndexFunc(s.rows.challenges, func(c domain.PasskeyChallenge) bool { return bytes.Equal(c.Challenge, challenge) })
	if i < 0 {
		return nil
	}
	return &s.rows.challenges[i]
}
