package memory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Lanes returns copies of every lane, by position and then key.
func (s *Store) Lanes(context.Context) ([]domain.Lane, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Lane, 0, len(s.rows.lanes))
	for _, l := range s.rows.lanes {
		l.AcceptsFrom = append([]string{}, l.AcceptsFrom...)
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b domain.Lane) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.Key, b.Key))
	})
	return out, nil
}

// PutLane keeps a copy of l. Like the database it refuses a key another lane has, and keeps a
// stored lane's key.
func (s *Store) PutLane(_ context.Context, l domain.Lane) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if before, ok := s.rows.lanes[l.ID]; ok {
		l.Key = before.Key
	}
	for _, other := range s.rows.lanes {
		if other.ID != l.ID && other.Key == l.Key {
			return fmt.Errorf("%w: lane %s", ErrDuplicate, l.Key)
		}
	}
	l.AcceptsFrom = append([]string{}, l.AcceptsFrom...)
	s.rows.lanes[l.ID] = l
	return nil
}

// LockLanes does nothing: units of this store run one at a time.
func (s *Store) LockLanes(context.Context) error { return nil }
