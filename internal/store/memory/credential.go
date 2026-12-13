package memory

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Credential returns a copy of the credential, or ops.ErrNotFound.
func (s *Store) Credential(_ context.Context, id uuid.UUID) (domain.Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.rows.credentials[id]
	if !ok {
		return domain.Credential{}, ops.ErrNotFound
	}
	return cloneCredential(c), nil
}

// CredentialByHash returns a copy of the credential with the secret's hash, or ops.ErrNotFound.
func (s *Store) CredentialByHash(_ context.Context, secretHash string) (domain.Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.rows.credentials {
		if c.SecretHash == secretHash {
			return cloneCredential(c), nil
		}
	}
	return domain.Credential{}, ops.ErrNotFound
}

// Credentials returns copies of every credential, or the actor's, newest first.
func (s *Store) Credentials(_ context.Context, actor *uuid.UUID) ([]domain.Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Credential{}
	for _, c := range s.rows.credentials {
		if actor == nil || c.Actor == *actor {
			out = append(out, cloneCredential(c))
		}
	}
	slices.SortFunc(out, func(a, b domain.Credential) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return slices.Compare(b.ID[:], a.ID[:])
	})
	return out, nil
}

// PutCredential keeps a copy of c. Like the database it keeps what a stored credential was issued
// with, and refuses a second hash, a second live name of one actor and a credential for system.
func (s *Store) PutCredential(_ context.Context, c domain.Credential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.Actor == domain.SystemActorID() {
		return fmt.Errorf("memory: a credential for the system actor (A-4)")
	}
	if before, ok := s.rows.credentials[c.ID]; ok {
		before.LastUsedAt, before.RevokedAt, before.RevokedBy, before.RevokeReason = c.LastUsedAt, c.RevokedAt, c.RevokedBy, c.RevokeReason
		c = before
	}
	for _, other := range s.rows.credentials {
		live := other.RevokedAt == nil && c.RevokedAt == nil
		if other.ID != c.ID && (other.SecretHash == c.SecretHash || (live && other.Actor == c.Actor && other.Name == c.Name)) {
			return fmt.Errorf("%w: credential %s", ErrDuplicate, c.Name)
		}
	}
	c.CreatedAt, c.ExpiresAt = domain.StorageTime(c.CreatedAt), domain.StorageTime(c.ExpiresAt)
	s.rows.credentials[c.ID] = cloneCredential(c)
	return nil
}

// TouchCredential moves last_used_at forward to at; an unknown id changes nothing.
func (s *Store) TouchCredential(_ context.Context, id uuid.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.rows.credentials[id]
	if ok && (c.LastUsedAt == nil || c.LastUsedAt.Before(at)) {
		at = domain.StorageTime(at)
		c.LastUsedAt = &at
		s.rows.credentials[id] = c
	}
	return nil
}

func cloneCredential(c domain.Credential) domain.Credential {
	c.Scopes = append([]domain.Capability{}, c.Scopes...)
	return c
}
