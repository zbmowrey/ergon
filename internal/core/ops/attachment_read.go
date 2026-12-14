package ops

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttachmentGet reads one attachment's fields (02#16.5).
const OpAttachmentGet = "attachment.get"

// GetAttachment reads one attachment's fields by its id (02#9).
func (c *Core) GetAttachment(ctx context.Context, caller domain.Caller, ref string) (domain.Attachment, error) {
	return read(ctx, c, caller, OpAttachmentGet, func(ctx context.Context) (domain.Attachment, error) {
		return c.attachment(ctx, ref)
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
