package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.AttachmentStore = (*Store)(nil)

// InsertAttachment stores the attachment row.
func (s *Store) InsertAttachment(ctx context.Context, a domain.Attachment) error {
	return s.q(ctx).InsertAttachment(ctx, sqlcdb.InsertAttachmentParams{
		ID: a.ID, TaskID: a.TaskID, Kind: a.Kind, Role: a.Role, Title: nstr(a.Title), Description: nstr(a.Description),
		Url: nstr(a.URL), Repo: nstr(a.Repo), Path: nstr(a.Path), Ref: nstr(a.Ref), Locator: nstr(a.Locator),
		ExternalSystem: nstr(a.ExternalSystem), ExternalID: nstr(a.ExternalID), AddedBy: a.AddedBy, CreatedAt: a.CreatedAt,
		FileName: nstr(a.FileName), MediaType: nstr(a.MediaType), SizeBytes: nint(a.SizeBytes), Sha256: nstr(a.SHA256),
	})
}

// Attachment reads one attachment by its id, or returns ops.ErrNotFound.
func (s *Store) Attachment(ctx context.Context, id uuid.UUID) (domain.Attachment, error) {
	return oneAttachment(s.q(ctx).GetAttachment(ctx, id))
}

// UpdateAttachment writes the attachment's role, title, description and removal.
func (s *Store) UpdateAttachment(ctx context.Context, a domain.Attachment) error {
	n, err := s.q(ctx).UpdateAttachment(ctx, sqlcdb.UpdateAttachmentParams{
		ID: a.ID, Role: a.Role, Title: nstr(a.Title), Description: nstr(a.Description),
		RemovedAt: ntime(a.RemovedAt), RemovedBy: nuuid(a.RemovedBy),
	})
	if err == nil && n == 0 {
		return ops.ErrNotFound
	}
	return err
}

// TaskAttachments reads the task's attachments, oldest first.
func (s *Store) TaskAttachments(ctx context.Context, task uuid.UUID) ([]domain.Attachment, error) {
	return attachmentsOf(s.q(ctx).ListTaskAttachments(ctx, task))
}

// ListAttachments reads a page of one task's attachments, oldest first, in one statement.
func (s *Store) ListAttachments(ctx context.Context, q ops.AttachmentQuery) ([]domain.Attachment, error) {
	p := sqlcdb.PageTaskAttachmentsParams{
		TaskID: q.Task, Kind: nstr(q.Kind), Role: nstr(q.Role), WithRemoved: q.Removed,
		RowLimit: int32(min(q.Limit, domain.PageMax+1)), //nolint:gosec // at most PageMax and the one that tells of more
	}
	if q.After != nil {
		p.AfterAt = sql.NullTime{Time: q.After.CreatedAt, Valid: true}
		p.AfterID = uuid.NullUUID{UUID: q.After.ID, Valid: true}
	}
	return attachmentsOf(s.q(ctx).PageTaskAttachments(ctx, p))
}

// TaskFile reads the task's file with the checksum, or returns ops.ErrNotFound.
func (s *Store) TaskFile(ctx context.Context, task uuid.UUID, sha256 string) (domain.Attachment, error) {
	return oneAttachment(s.q(ctx).GetTaskFile(ctx, sqlcdb.GetTaskFileParams{TaskID: task, Sha256: nstr(&sha256)}))
}

// FileBytes adds up the size of every stored file.
func (s *Store) FileBytes(ctx context.Context) (int64, error) {
	return s.q(ctx).FileBytes(ctx)
}

func oneAttachment(r sqlcdb.Attachment, err error) (domain.Attachment, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Attachment{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Attachment{}, err
	}
	return attachmentOf(r), nil
}

func attachmentsOf(rows []sqlcdb.Attachment, err error) ([]domain.Attachment, error) {
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attachment, 0, len(rows))
	for _, r := range rows {
		out = append(out, attachmentOf(r))
	}
	return out, nil
}

func attachmentOf(r sqlcdb.Attachment) domain.Attachment {
	a := domain.Attachment{
		ID: r.ID, TaskID: r.TaskID, Kind: r.Kind, Role: r.Role, Title: pstr[string](r.Title), Description: pstr[string](r.Description),
		URL: pstr[string](r.Url), Repo: pstr[string](r.Repo), Path: pstr[string](r.Path), Ref: pstr[string](r.Ref),
		Locator: pstr[string](r.Locator), ExternalSystem: pstr[string](r.ExternalSystem), ExternalID: pstr[string](r.ExternalID),
		AddedBy: r.AddedBy, CreatedAt: r.CreatedAt.UTC(), FileName: pstr[string](r.FileName), MediaType: pstr[string](r.MediaType),
		SizeBytes: pint(r.SizeBytes), SHA256: pstr[string](r.Sha256), RemovedBy: puuid(r.RemovedBy),
	}
	if t := ptime(r.RemovedAt); t != nil {
		u := t.UTC()
		a.RemovedAt = &u
	}
	if t := ptime(r.RedactedAt); t != nil {
		u := t.UTC()
		a.RedactedAt = &u
	}
	return a
}
