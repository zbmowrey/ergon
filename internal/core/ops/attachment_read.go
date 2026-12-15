package ops

import (
	"context"
	"errors"
	"io"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttachmentGet reads one attachment's fields (02#16.5); OpAttachmentDownload its bytes (AT-3).
const (
	OpAttachmentGet      = "attachment.get"
	OpAttachmentDownload = "attachment.download"
)

// AttachmentContent is attachment.download's answer: the file, and its bytes as Body is read.
// The caller closes Body.
type AttachmentContent struct {
	Attachment domain.Attachment
	Body       io.ReadCloser
}

// GetAttachment reads one attachment's fields by its id (02#9).
func (c *Core) GetAttachment(ctx context.Context, caller domain.Caller, ref string) (domain.Attachment, error) {
	return read(ctx, c, caller, OpAttachmentGet, func(ctx context.Context) (domain.Attachment, error) {
		return c.attachment(ctx, ref)
	})
}

// DownloadAttachment opens a file's bytes (AT-3), read chunk by chunk as Body is read. Only a file
// has bytes; a removed file's bytes are for admin only (04#9).
func (c *Core) DownloadAttachment(ctx context.Context, caller domain.Caller, ref string) (AttachmentContent, error) {
	return read(ctx, c, caller, OpAttachmentDownload, func(ctx context.Context) (AttachmentContent, error) {
		a, err := c.attachment(ctx, ref)
		if err != nil {
			return AttachmentContent{}, err
		}
		if a.Kind != domain.AttachmentFile {
			return AttachmentContent{}, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the attachment has no bytes in Ergon", Fields: []domain.FieldProblem{{
				Field: "attachment", Code: domain.FieldNotAllowed, Problem: "is a " + a.Kind + ", not a file: its own fields say where it points",
			}}}
		}
		if a.RemovedAt != nil {
			if aerr := c.adminOnly(ctx, caller, "a removed file's bytes are for admin only"); aerr != nil {
				return AttachmentContent{}, aerr
			}
		}
		if a.RedactedAt != nil {
			return AttachmentContent{Attachment: a}, ErrRedacted
		}
		body, err := c.ports.Blobs.OpenBlob(ctx, a.ID)
		return AttachmentContent{Attachment: a, Body: body}, err
	})
}

// attachment reads one attachment by its id; anything else is not_found.
func (c *Core) attachment(ctx context.Context, ref string) (domain.Attachment, error) {
	missing := &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityAttachment, Detail: "no attachment " + ref}
	id, err := uuid.Parse(ref)
	if err != nil {
		return domain.Attachment{}, missing
	}
	a, err := c.ports.Attachments.Attachment(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return domain.Attachment{}, missing
	}
	return a, err
}
