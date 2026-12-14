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

// InsertAttachment keeps a; a second attachment with its id is ErrDuplicate.
func (s *Store) InsertAttachment(_ context.Context, a domain.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.rows.attachments, func(k domain.Attachment) bool { return k.ID == a.ID }) {
		return ErrDuplicate
	}
	a.CreatedAt = domain.StorageTime(a.CreatedAt)
	s.rows.attachments = append(s.rows.attachments, a)
	return nil
}

func sameFile(a, b domain.Attachment) bool {
	return a.Kind == domain.AttachmentFile && b.Kind == domain.AttachmentFile && a.TaskID == b.TaskID &&
		a.SHA256 != nil && b.SHA256 != nil && *a.SHA256 == *b.SHA256
}

// Attachment returns the attachment with id, or ops.ErrNotFound.
func (s *Store) Attachment(_ context.Context, id uuid.UUID) (domain.Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.rows.attachments {
		if a.ID == id {
			return a, nil
		}
	}
	return domain.Attachment{}, ops.ErrNotFound
}

// UpdateAttachment writes a's role, title, description and removal over the attachment with its id.
func (s *Store) UpdateAttachment(_ context.Context, a domain.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.rows.attachments, func(k domain.Attachment) bool { return k.ID == a.ID })
	if i < 0 {
		return ops.ErrNotFound
	}
	k := s.rows.attachments[i]
	k.Role, k.Title, k.Description, k.RemovedBy = a.Role, a.Title, a.Description, a.RemovedBy
	k.RemovedAt = nil
	if a.RemovedAt != nil {
		at := domain.StorageTime(*a.RemovedAt)
		k.RemovedAt = &at
	}
	s.rows.attachments[i] = k
	return nil
}

// TaskAttachments returns the task's attachments, oldest first, as the database orders them.
func (s *Store) TaskAttachments(_ context.Context, task uuid.UUID) ([]domain.Attachment, error) {
	return s.attachmentsWhere(ops.AttachmentQuery{Task: task, Removed: true}), nil
}

// ListAttachments returns a page of one task's attachments, oldest first.
func (s *Store) ListAttachments(_ context.Context, q ops.AttachmentQuery) ([]domain.Attachment, error) {
	out := s.attachmentsWhere(q)
	return out[:min(len(out), max(q.Limit, 0), domain.PageMax)], nil
}

// attachmentsWhere is every attachment q matches, oldest first; q.Limit is not applied.
func (s *Store) attachmentsWhere(q ops.AttachmentQuery) []domain.Attachment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Attachment{}
	for _, a := range s.rows.attachments {
		if a.TaskID == q.Task && (q.Kind == nil || *q.Kind == a.Kind) && (q.Role == nil || *q.Role == a.Role) &&
			(q.Removed || a.RemovedAt == nil) && (q.After == nil || attachmentOrder(*q.After, a) < 0) {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, attachmentOrder)
	return out
}

// TaskFile returns the task's file with the checksum, or ops.ErrNotFound.
func (s *Store) TaskFile(_ context.Context, task uuid.UUID, sha256 string) (domain.Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.rows.attachments {
		if sameFile(a, domain.Attachment{Kind: domain.AttachmentFile, TaskID: task, SHA256: &sha256}) {
			return a, nil
		}
	}
	return domain.Attachment{}, ops.ErrNotFound
}

// FileBytes adds up the size of every kept file.
func (s *Store) FileBytes(_ context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, a := range s.rows.attachments {
		if a.SizeBytes != nil {
			n += *a.SizeBytes
		}
	}
	return n, nil
}

func attachmentOrder(a, b domain.Attachment) int {
	return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), bytes.Compare(a.ID[:], b.ID[:]))
}

var _ ops.AttachmentStore = (*Store)(nil)
