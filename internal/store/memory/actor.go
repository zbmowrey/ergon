package memory

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Actor returns a copy of the actor, or ops.ErrNotFound.
func (s *Store) Actor(_ context.Context, id uuid.UUID) (domain.Actor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.rows.actors[id]
	if !ok {
		return domain.Actor{}, ops.ErrNotFound
	}
	return cloneActor(a), nil
}

// ActorByHandle returns a copy of the actor with the handle, or ops.ErrNotFound.
func (s *Store) ActorByHandle(_ context.Context, handle string) (domain.Actor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.rows.actors {
		if a.Handle == handle {
			return cloneActor(a), nil
		}
	}
	return domain.Actor{}, ops.ErrNotFound
}

// Actors returns copies of every actor, by handle.
func (s *Store) Actors(context.Context) ([]domain.Actor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Actor, 0, len(s.rows.actors))
	for _, a := range s.rows.actors {
		out = append(out, cloneActor(a))
	}
	slices.SortFunc(out, func(a, b domain.Actor) int { return strings.Compare(a.Handle, b.Handle) })
	return out, nil
}

// PutActor keeps a copy of a. Like the database it refuses a handle another actor has and a
// second owner, and keeps a stored actor's handle and is_owner.
func (s *Store) PutActor(_ context.Context, a domain.Actor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if before, ok := s.rows.actors[a.ID]; ok {
		a.Handle, a.IsOwner, a.CreatedAt = before.Handle, before.IsOwner, before.CreatedAt
	}
	for _, other := range s.rows.actors {
		if other.ID != a.ID && (other.Handle == a.Handle || (other.IsOwner && a.IsOwner)) {
			return fmt.Errorf("%w: actor %s", ErrDuplicate, a.Handle)
		}
	}
	a.CreatedAt = domain.StorageTime(a.CreatedAt)
	s.rows.actors[a.ID] = cloneActor(a)
	return nil
}

func cloneActor(a domain.Actor) domain.Actor {
	a.Capabilities = append([]domain.Capability{}, a.Capabilities...)
	return a
}
