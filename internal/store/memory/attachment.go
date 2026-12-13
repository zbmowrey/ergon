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

// InsertAttachment keeps a.
func (s *Store) InsertAttachment(_ context.Context, a domain.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a.CreatedAt = domain.StorageTime(a.CreatedAt)
	s.rows.attachments = append(s.rows.attachments, a)
	return nil
}

// TaskAttachments returns the task's attachments, oldest first, as the database orders them.
func (s *Store) TaskAttachments(_ context.Context, task uuid.UUID) ([]domain.Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Attachment{}
	for _, a := range s.rows.attachments {
		if a.TaskID == task {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b domain.Attachment) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), bytes.Compare(a.ID[:], b.ID[:]))
	})
	return out, nil
}

var _ ops.AttachmentStore = (*Store)(nil)
