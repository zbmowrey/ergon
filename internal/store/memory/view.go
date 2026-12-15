package memory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Views returns every view, by position and then name.
func (s *Store) Views(context.Context) ([]domain.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.View, 0, len(s.rows.views))
	for _, v := range s.rows.views {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b domain.View) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.Name, b.Name), slices.Compare(a.ID[:], b.ID[:]))
	})
	return out, nil
}

// PutView keeps v. Like the database it refuses a slug another view has, a second default, and
// keeps whether a stored view is built in.
func (s *Store) PutView(_ context.Context, v domain.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if before, ok := s.rows.views[v.ID]; ok {
		v.Builtin, v.CreatedAt = before.Builtin, before.CreatedAt
	}
	for _, other := range s.rows.views {
		if other.ID != v.ID && (other.Slug == v.Slug || (other.IsDefault && v.IsDefault)) {
			return fmt.Errorf("%w: view %s", ErrDuplicate, v.Slug)
		}
	}
	v.CreatedAt, v.UpdatedAt = domain.StorageTime(v.CreatedAt), domain.StorageTime(v.UpdatedAt)
	s.rows.views[v.ID] = v
	return nil
}

// DeleteView removes the view with id; like the database it keeps a built-in one.
func (s *Store) DeleteView(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.rows.views[id]; ok && v.Builtin {
		return fmt.Errorf("memory: a built-in view is hidden, never deleted (SV-4)")
	}
	delete(s.rows.views, id)
	return nil
}

// LockViews does nothing: units of this store run one at a time.
func (s *Store) LockViews(context.Context) error { return nil }
