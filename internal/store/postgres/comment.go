package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.CommentStore = (*Store)(nil)

// InsertComment stores the comment row.
func (s *Store) InsertComment(ctx context.Context, c domain.Comment) error {
	return s.q(ctx).InsertComment(ctx, sqlcdb.InsertCommentParams{
		ID: c.ID, TaskID: c.TaskID, Author: c.Author, OnBehalfOf: nuuid(c.OnBehalfOf), Kind: c.Kind, Body: c.Body,
		ReplyTo: nuuid(c.ReplyTo), CreatedAt: c.CreatedAt, Version: c.Version, AttemptID: nuuid(c.AttemptID),
	})
}

// UpdateComment stores an edited comment's body, edited_at and version.
func (s *Store) UpdateComment(ctx context.Context, c domain.Comment) error {
	return s.q(ctx).UpdateComment(ctx, sqlcdb.UpdateCommentParams{ID: c.ID, Body: c.Body, EditedAt: sql.NullTime{Time: c.EditedAt.UTC(), Valid: c.EditedAt != nil}, Version: c.Version})
}

// Comment reads one comment by its id, or returns ops.ErrNotFound.
func (s *Store) Comment(ctx context.Context, id uuid.UUID) (domain.Comment, error) {
	r, err := s.q(ctx).GetComment(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Comment{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Comment{}, err
	}
	return commentOf(r), nil
}

// TaskComments reads a page of one task's comments, oldest or newest first, in one statement.
func (s *Store) TaskComments(ctx context.Context, q ops.CommentQuery) ([]domain.Comment, error) {
	p := sqlcdb.ListTaskCommentsParams{
		TaskID: q.Task, AttemptID: nuuid(q.Attempt),
		RowLimit: int32(min(q.Limit, domain.PageMax+1)), //nolint:gosec // at most PageMax and the one that tells of more
	}
	if len(q.Kinds) > 0 {
		p.Kinds = sql.NullString{String: strings.Join(q.Kinds, ","), Valid: true}
	}
	if q.Since != nil {
		p.Since = sql.NullTime{Time: q.Since.UTC(), Valid: true}
	}
	if q.After != nil {
		p.AfterAt = sql.NullTime{Time: q.After.CreatedAt, Valid: true}
		p.AfterID = uuid.NullUUID{UUID: q.After.ID, Valid: true}
	}
	var rows []sqlcdb.Comment
	var err error
	if q.Newest {
		rows, err = s.q(ctx).ListTaskCommentsNewest(ctx, sqlcdb.ListTaskCommentsNewestParams(p))
	} else {
		rows, err = s.q(ctx).ListTaskComments(ctx, p)
	}
	if err != nil {
		return nil, err
	}
	out := make([]domain.Comment, 0, len(rows))
	for _, r := range rows {
		out = append(out, commentOf(r))
	}
	return out, nil
}

// LastComments reads one task's last n comments, oldest first, in one statement.
func (s *Store) LastComments(ctx context.Context, task uuid.UUID, n int) ([]domain.Comment, error) {
	rows, err := s.q(ctx).LastTaskComments(ctx, sqlcdb.LastTaskCommentsParams{TaskID: task, RowLimit: int32(min(n, domain.PageMax))}) //nolint:gosec // at most PageMax
	if err != nil {
		return nil, err
	}
	out := make([]domain.Comment, 0, len(rows))
	for _, r := range rows {
		out = append(out, commentOf(r))
	}
	return out, nil
}

func commentOf(r sqlcdb.Comment) domain.Comment {
	return domain.Comment{
		ID: r.ID, TaskID: r.TaskID, AttemptID: puuid(r.AttemptID), Author: r.Author, OnBehalfOf: puuid(r.OnBehalfOf), Kind: r.Kind, Body: r.Body,
		ReplyTo: puuid(r.ReplyTo), CreatedAt: r.CreatedAt.UTC(), EditedAt: editedAt(r.EditedAt), Version: r.Version,
	}
}

func editedAt(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}
