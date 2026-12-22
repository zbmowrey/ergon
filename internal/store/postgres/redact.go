package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// RedactEvents replaces the field's values in the events about the row (E-7); the trigger of
// schema 0019 lets the update through for this transaction only.
func (s *Store) RedactEvents(ctx context.Context, entity domain.Entity, id uuid.UUID, field string) error {
	q := s.q(ctx)
	if err := q.AllowRedaction(ctx); err != nil {
		return err
	}
	_, err := q.RedactEventChanges(ctx, sqlcdb.RedactEventChangesParams{Field: field, Marker: domain.RedactedMarkerJSON(), Entity: string(entity), EntityID: id})
	return err
}

// RedactComment writes the comment's body.
func (s *Store) RedactComment(ctx context.Context, c domain.Comment) error {
	return updated(s.q(ctx).RedactComment(ctx, sqlcdb.RedactCommentParams{ID: c.ID, Body: c.Body}))
}

// RedactRun writes the run's texts.
func (s *Store) RedactRun(ctx context.Context, r domain.ScheduledRun) error {
	return updated(s.q(ctx).RedactRun(ctx, sqlcdb.RedactRunParams{ID: r.ID, Job: r.Job, Title: nstr(r.Title), Model: nstr(r.Model), Outcome: nstr(r.Outcome)}))
}

// RedactAttachment writes the attachment's text fields and redacted_at, and deletes a redacted
// file's chunks.
func (s *Store) RedactAttachment(ctx context.Context, a domain.Attachment) error {
	q := s.q(ctx)
	err := updated(q.RedactAttachment(ctx, sqlcdb.RedactAttachmentParams{
		ID: a.ID, Title: nstr(a.Title), Description: nstr(a.Description), Url: nstr(a.URL), Repo: nstr(a.Repo),
		Path: nstr(a.Path), Ref: nstr(a.Ref), Locator: nstr(a.Locator), ExternalSystem: nstr(a.ExternalSystem),
		ExternalID: nstr(a.ExternalID), FileName: nstr(a.FileName), RedactedAt: ntime(a.RedactedAt),
	}))
	if err != nil || a.RedactedAt == nil {
		return err
	}
	return q.DeleteAttachmentChunks(ctx, a.ID)
}

// updated is ops.ErrNotFound for an update that matched no row.
func updated(n int64, err error) error {
	if err == nil && n == 0 {
		return ops.ErrNotFound
	}
	return err
}
