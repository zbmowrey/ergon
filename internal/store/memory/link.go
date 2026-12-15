package memory

import (
	"bytes"
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var _ ops.LinkStore = (*Store)(nil)

// InsertLink keeps l; a second link of one kind between the same tasks is ErrDuplicate, as the
// database's unique key refuses it.
func (s *Store) InsertLink(_ context.Context, l domain.Link) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.rows.links {
		if k.ID == l.ID || (k.From == l.From && k.To == l.To && k.Kind == l.Kind) {
			return ErrDuplicate
		}
	}
	l.CreatedAt = domain.StorageTime(l.CreatedAt)
	s.rows.links = append(s.rows.links, l)
	return nil
}

// Link returns the link with id, or ops.ErrNotFound.
func (s *Store) Link(_ context.Context, id uuid.UUID) (domain.Link, error) {
	return s.findLink(func(l domain.Link) bool { return l.ID == id })
}

// FindLink returns the link of kind from one task to another, or ops.ErrNotFound.
func (s *Store) FindLink(_ context.Context, from, to uuid.UUID, kind string) (domain.Link, error) {
	return s.findLink(func(l domain.Link) bool { return l.From == from && l.To == to && l.Kind == kind })
}

// DeleteLink drops the link with id; none is not an error, as a DELETE that matches no row.
func (s *Store) DeleteLink(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows.links = slices.DeleteFunc(slices.Clone(s.rows.links), func(l domain.Link) bool { return l.ID == id })
	return nil
}

// TaskLinks returns a task's links from either end, oldest first.
func (s *Store) TaskLinks(_ context.Context, task uuid.UUID) ([]domain.Link, error) {
	out := s.links(func(l domain.Link) bool { return l.From == task || l.To == task })
	slices.SortFunc(out, func(a, b domain.Link) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), bytes.Compare(a.ID[:], b.ID[:]))
	})
	return out, nil
}

// DependsOn returns the depends_on links out of one task, by the task they point at.
func (s *Store) DependsOn(_ context.Context, task uuid.UUID) ([]domain.Link, error) {
	out := s.links(func(l domain.Link) bool { return l.From == task && l.Kind == domain.LinkDependsOn })
	slices.SortFunc(out, func(a, b domain.Link) int { return bytes.Compare(a.To[:], b.To[:]) })
	return out, nil
}

// DependsOnOf returns the depends_on links out of any of tasks, by the task they leave, then the
// task they point at.
func (s *Store) DependsOnOf(_ context.Context, tasks []uuid.UUID) ([]domain.Link, error) {
	out := s.links(func(l domain.Link) bool { return slices.Contains(tasks, l.From) && l.Kind == domain.LinkDependsOn })
	slices.SortFunc(out, func(a, b domain.Link) int {
		return cmp.Or(bytes.Compare(a.From[:], b.From[:]), bytes.Compare(a.To[:], b.To[:]))
	})
	return out, nil
}

// LockGraph does nothing: units of this store run one at a time.
func (s *Store) LockGraph(context.Context) error { return nil }

func (s *Store) findLink(match func(domain.Link) bool) (domain.Link, error) {
	if found := s.links(match); len(found) > 0 {
		return found[0], nil
	}
	return domain.Link{}, ops.ErrNotFound
}

func (s *Store) links(match func(domain.Link) bool) []domain.Link {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Link{}
	for _, l := range s.rows.links {
		if match(l) {
			out = append(out, l)
		}
	}
	return out
}
