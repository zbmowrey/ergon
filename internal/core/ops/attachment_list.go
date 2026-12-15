package ops

import (
	"context"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttachmentList reads a page of one task's attachments (02#16.5).
const OpAttachmentList = "attachment.list"

// The details of attachment.list's refusals of its input.
const filterNotValid, pageNotValid = "the filter is not valid", "the page is not valid"

// AttachmentList is what attachment.list takes: the task by id or key, the kind and role to keep
// (any when nil), whether removed ones are kept, the cursor (the id of the last attachment of
// the page before) and how many (0: PageDefault).
type AttachmentList struct {
	Task       string
	Kind, Role *string
	Removed    bool
	Cursor     string
	Limit      int
}

// AttachmentPage is a page of attachments, oldest first; More says that later ones were left out.
type AttachmentPage struct {
	Attachments []domain.Attachment
	More        bool
}

// ListAttachments reads a page of a task's attachments, oldest first: not removed ones unless
// asked (02#9), of the kind and role asked for.
func (c *Core) ListAttachments(ctx context.Context, caller domain.Caller, in AttachmentList) (AttachmentPage, error) {
	return read(ctx, c, caller, OpAttachmentList, func(ctx context.Context) (AttachmentPage, error) {
		limit, err := Page{Limit: in.Limit}.check()
		if err == nil {
			err = checkAttachmentFilter(in)
		}
		if err != nil {
			return AttachmentPage{}, err
		}
		t, err := c.task(ctx, in.Task)
		if err != nil {
			return AttachmentPage{}, err
		}
		after, err := c.attachmentCursor(ctx, t.ID, in.Cursor)
		if err != nil {
			return AttachmentPage{}, err
		}
		rows, err := c.ports.Attachments.ListAttachments(ctx, AttachmentQuery{
			Task: t.ID, Kind: in.Kind, Role: in.Role, Removed: in.Removed, After: after, Limit: limit + 1,
		})
		if err != nil {
			return AttachmentPage{}, err
		}
		return AttachmentPage{Attachments: rows[:min(len(rows), limit)], More: len(rows) > limit}, nil
	})
}

func checkAttachmentFilter(in AttachmentList) error {
	var p []domain.FieldProblem
	if in.Kind != nil && !domain.AttachmentKindValid(*in.Kind) {
		p = append(p, domain.FieldProblem{Field: "kind", Code: domain.FieldNotAllowed, Problem: "must be one of file, link, path, commit, pull_request or knowledge"})
	}
	if in.Role != nil && !domain.AttachmentRoleValid(*in.Role) {
		p = append(p, domain.FieldProblem{Field: "role", Code: domain.FieldNotAllowed, Problem: "must be one of context, evidence or other"})
	}
	if len(p) > 0 {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: filterNotValid, Fields: p}
	}
	return nil
}

// attachmentCursor is the attachment a page continues after: cursor is its id, on task.
func (c *Core) attachmentCursor(ctx context.Context, task uuid.UUID, cursor string) (*domain.Attachment, error) {
	if cursor == "" {
		return nil, nil
	}
	a, err := c.attachment(ctx, cursor)
	if _, refused := domain.RefusalOf(err); refused || (err == nil && a.TaskID != task) {
		return nil, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: pageNotValid, Fields: []domain.FieldProblem{{
			Field: fieldCursor, Code: domain.FieldMalformed, Problem: "must be the next_cursor of a page of this task's attachments",
		}}}
	}
	return &a, err
}
