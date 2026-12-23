package memory

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// RedactEvents replaces the field's values with the marker in the events about the row (E-7).
// An event is never changed in place: the redacted one takes its slot.
func (s *Store) RedactEvents(_ context.Context, entity domain.Entity, id uuid.UUID, field string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	marker := domain.RedactedMarkerJSON()
	for i, e := range s.rows.events {
		if e.Entity != entity || e.EntityID != id {
			continue
		}
		changes := slices.Clone(e.Changes)
		for j, c := range changes {
			if c.Field != field {
				continue
			}
			if string(c.Before) != "null" {
				changes[j].Before = marker
			}
			if string(c.After) != "null" {
				changes[j].After = marker
			}
		}
		e.Changes = changes
		s.rows.events[i] = e
	}
	return nil
}

// RedactComment writes the comment's body, or returns ops.ErrNotFound.
func (s *Store) RedactComment(_ context.Context, c domain.Comment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.rows.comments, func(k domain.Comment) bool { return k.ID == c.ID })
	if i < 0 {
		return ops.ErrNotFound
	}
	k := s.rows.comments[i]
	k.Body = c.Body
	s.rows.comments[i] = k
	return nil
}

// RedactRun writes the run's texts, or returns ops.ErrNotFound.
func (s *Store) RedactRun(_ context.Context, r domain.ScheduledRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.rows.runs, func(k domain.ScheduledRun) bool { return k.ID == r.ID })
	if i < 0 {
		return ops.ErrNotFound
	}
	k := s.rows.runs[i]
	k.Job, k.Title, k.Model, k.Outcome = r.Job, r.Title, r.Model, r.Outcome
	s.rows.runs[i] = k
	return nil
}

// RedactAttachment writes the attachment's text fields and redacted_at, and drops a redacted
// file's bytes; or returns ops.ErrNotFound.
func (s *Store) RedactAttachment(_ context.Context, a domain.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.rows.attachments, func(k domain.Attachment) bool { return k.ID == a.ID })
	if i < 0 {
		return ops.ErrNotFound
	}
	k := s.rows.attachments[i]
	k.Title, k.Description, k.URL, k.Repo, k.Path = a.Title, a.Description, a.URL, a.Repo, a.Path
	k.Ref, k.Locator, k.ExternalSystem, k.ExternalID, k.FileName = a.Ref, a.Locator, a.ExternalSystem, a.ExternalID, a.FileName
	k.RedactedAt = a.RedactedAt
	s.rows.attachments[i] = k
	if a.RedactedAt != nil {
		delete(s.rows.blobs, a.ID)
	}
	return nil
}
