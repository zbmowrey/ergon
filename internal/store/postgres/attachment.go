package postgres

import (
	"context"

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
	})
}

// TaskAttachments reads the task's attachments, oldest first.
func (s *Store) TaskAttachments(ctx context.Context, task uuid.UUID) ([]domain.Attachment, error) {
	rows, err := s.q(ctx).ListTaskAttachments(ctx, task)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attachment, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.Attachment{
			ID: r.ID, TaskID: r.TaskID, Kind: r.Kind, Role: r.Role, Title: pstr[string](r.Title), Description: pstr[string](r.Description),
			URL: pstr[string](r.Url), Repo: pstr[string](r.Repo), Path: pstr[string](r.Path), Ref: pstr[string](r.Ref),
			Locator: pstr[string](r.Locator), ExternalSystem: pstr[string](r.ExternalSystem), ExternalID: pstr[string](r.ExternalID),
			AddedBy: r.AddedBy, CreatedAt: r.CreatedAt.UTC(),
		})
	}
	return out, nil
}
