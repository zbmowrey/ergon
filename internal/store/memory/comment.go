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

var _ ops.CommentStore = (*Store)(nil)

// InsertComment keeps c; a second comment with its id is ErrDuplicate.
func (s *Store) InsertComment(_ context.Context, c domain.Comment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.rows.comments, func(k domain.Comment) bool { return k.ID == c.ID }) {
		return ErrDuplicate
	}
	c.CreatedAt = domain.StorageTime(c.CreatedAt)
	s.rows.comments = append(s.rows.comments, c)
	return nil
}

// UpdateComment replaces the stored comment with c's id, or returns ops.ErrNotFound.
func (s *Store) UpdateComment(_ context.Context, c domain.Comment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, k := range s.rows.comments {
		if k.ID == c.ID {
			s.rows.comments[i] = c
			return nil
		}
	}
	return ops.ErrNotFound
}

// Comment returns the comment with id, or ops.ErrNotFound.
func (s *Store) Comment(_ context.Context, id uuid.UUID) (domain.Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.rows.comments {
		if c.ID == id {
			return c, nil
		}
	}
	return domain.Comment{}, ops.ErrNotFound
}

// TaskComments returns a page of one task's comments, oldest or newest first, as the database orders them.
func (s *Store) TaskComments(_ context.Context, q ops.CommentQuery) ([]domain.Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := commentOrder
	if q.Newest {
		order = func(a, b domain.Comment) int { return commentOrder(b, a) }
	}
	out := []domain.Comment{}
	for _, c := range s.rows.comments {
		if c.TaskID == q.Task && (len(q.Kinds) == 0 || slices.Contains(q.Kinds, c.Kind)) &&
			(q.Attempt == nil || (c.AttemptID != nil && *c.AttemptID == *q.Attempt)) && (q.Since == nil || c.CreatedAt.After(*q.Since)) && (q.After == nil || order(*q.After, c) < 0) {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, order)
	return out[:min(len(out), q.Limit, domain.PageMax+1)], nil // the one past PageMax tells of more
}

// LastComments returns one task's last n comments, oldest first.
func (s *Store) LastComments(_ context.Context, task uuid.UUID, n int) ([]domain.Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Comment{}
	for _, c := range s.rows.comments {
		if c.TaskID == task {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, commentOrder)
	return out[max(0, len(out)-min(n, domain.PageMax)):], nil
}

func commentOrder(a, b domain.Comment) int {
	return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), bytes.Compare(a.ID[:], b.ID[:]))
}
