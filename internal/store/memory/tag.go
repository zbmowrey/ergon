package memory

import (
	"context"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Tag returns the tag with the name, or ops.ErrNotFound.
func (s *Store) Tag(_ context.Context, name string) (domain.Tag, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.rows.tags[name]
	if !ok {
		return domain.Tag{}, ops.ErrNotFound
	}
	return t, nil
}

// Tags returns a page of tags by name, each with the number of tasks that hold it.
func (s *Store) Tags(_ context.Context, q ops.TagQuery) ([]ops.TagUse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.rows.tags))
	for name := range s.rows.tags {
		if name > q.After {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	out := []ops.TagUse{}
	for _, name := range names[:min(len(names), q.Limit)] {
		uses := 0
		for _, t := range s.rows.tasks {
			if slices.Contains(t.Tags, name) {
				uses++
			}
		}
		out = append(out, ops.TagUse{Tag: s.rows.tags[name], Uses: uses})
	}
	return out, nil
}

// PutTag keeps t in place of the tag with its name, keeping that tag's id and created_at.
func (s *Store) PutTag(_ context.Context, t domain.Tag) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if before, ok := s.rows.tags[t.Name]; ok {
		t.ID, t.CreatedAt = before.ID, before.CreatedAt
	}
	t.CreatedAt = domain.StorageTime(t.CreatedAt)
	s.rows.tags[t.Name] = t
	return nil
}

// AddTags keeps each tag whose name is not there yet, with no description or color.
func (s *Store) AddTags(_ context.Context, tags []domain.Tag) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range tags {
		if _, ok := s.rows.tags[t.Name]; !ok {
			s.rows.tags[t.Name] = domain.Tag{ID: t.ID, Name: t.Name, CreatedAt: domain.StorageTime(t.CreatedAt)}
		}
	}
	return nil
}
