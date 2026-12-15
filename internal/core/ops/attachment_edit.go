package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttachmentUpdate changes an attachment's title, description or role (02#9); OpAttachmentRemove
// hides it.
const (
	OpAttachmentUpdate = "attachment.update"
	OpAttachmentRemove = "attachment.remove"
)

// AttachmentUpdate is what attachment.update takes: the attachment by id, its new title,
// description or role, and the event's reason.
type AttachmentUpdate struct {
	Attachment string                `json:"attachment"`
	Edit       domain.AttachmentEdit `json:"edit"`
	Reason     *string               `json:"reason,omitempty"`
}

// AttachmentChanged is the answer of attachment.update and attachment.remove: attachment.add's
// shape, the attachment as it now is and its task.
type AttachmentChanged = AttachmentAdded

// AttachmentRemove is what attachment.remove takes: the attachment by id and the event's reason.
type AttachmentRemove struct {
	Attachment string  `json:"attachment"`
	Reason     *string `json:"reason,omitempty"`
}

// attachmentChange is one change of an attachment: which, the operation and its reason, and what
// it does to the attachment.
type attachmentChange struct {
	ref, op string
	reason  *string
	apply   func(domain.Attachment) domain.Attachment
}

// UpdateAttachment changes an attachment's title, description or role (02#9), for the actor who
// added it or an admin. A change to nothing writes no event.
func (c *Core) UpdateAttachment(ctx context.Context, caller domain.Caller, in AttachmentUpdate) (AttachmentChanged, error) {
	out, err := write(ctx, c, caller, writeOp[AttachmentUpdate, *AttachmentChanged]{
		op: OpAttachmentUpdate, in: in,
		validate: func(in AttachmentUpdate) error {
			if err := domain.CheckAttachmentEdit(in.Edit); err != nil {
				return err
			}
			return domain.CheckReason(in.Reason)
		},
		body: func(ctx context.Context, in AttachmentUpdate, now time.Time) (*AttachmentChanged, []effect, error) {
			return c.changeAttachment(ctx, caller, attachmentChange{ref: in.Attachment, op: OpAttachmentUpdate, reason: in.Reason, apply: in.Edit.Edited}, now)
		},
	})
	if err != nil {
		return AttachmentChanged{}, err
	}
	return *out, nil
}

// RemoveAttachment hides an attachment from the bundle and the default lists (02#9), for the actor
// who added it or an admin; its row and bytes stay, a file's for admin to read (04#9). Removing a
// removed attachment changes nothing and writes no event.
func (c *Core) RemoveAttachment(ctx context.Context, caller domain.Caller, in AttachmentRemove) (AttachmentChanged, error) {
	out, err := write(ctx, c, caller, writeOp[AttachmentRemove, *AttachmentChanged]{
		op: OpAttachmentRemove, in: in, validate: func(in AttachmentRemove) error { return domain.CheckReason(in.Reason) },
		body: func(ctx context.Context, in AttachmentRemove, now time.Time) (*AttachmentChanged, []effect, error) {
			return c.changeAttachment(ctx, caller, attachmentChange{ref: in.Attachment, op: OpAttachmentRemove, reason: in.Reason, apply: func(a domain.Attachment) domain.Attachment {
				if a.RemovedAt == nil {
					at := domain.StorageTime(now)
					a.RemovedAt, a.RemovedBy = &at, &caller.ActorID
				}
				return a
			}}, now)
		},
	})
	if err != nil {
		return AttachmentChanged{}, err
	}
	return *out, nil
}

// adminOnly refuses the caller, forbidden naming admin, unless it may act as admin (04#3.2).
func (c *Core) adminOnly(ctx context.Context, caller domain.Caller, detail string) error {
	admin, err := c.callerCan(ctx, caller, domain.CapAdmin)
	if err != nil || admin {
		return err
	}
	return &domain.RefusalError{Code: domain.CodeForbidden, Capability: domain.CapAdmin, Detail: detail}
}

// changeAttachment applies change to the attachment ref under its task's lock, for the actor who
// added it or an admin, and writes the attachment and its event when anything changed.
func (c *Core) changeAttachment(ctx context.Context, caller domain.Caller, ch attachmentChange, now time.Time) (*AttachmentChanged, []effect, error) {
	a, err := c.attachment(ctx, ch.ref)
	if err != nil {
		return nil, nil, err
	}
	if a.AddedBy != caller.ActorID {
		if aerr := c.adminOnly(ctx, caller, "only the actor who added an attachment, or an admin, changes it"); aerr != nil {
			return nil, nil, aerr
		}
	}
	t, err := c.taskForUpdate(ctx, a.TaskID.String())
	if err != nil {
		return nil, nil, err
	}
	after := ch.apply(a)
	changes := domain.AttachmentEditChanges(a, after)
	out := &AttachmentChanged{Attachment: after, Task: t}
	if len(changes) == 0 {
		return out, nil, nil
	}
	if err = c.ports.Attachments.UpdateAttachment(ctx, after); err != nil {
		return nil, nil, err
	}
	out.Task.LastActivityAt = now // a row on the task: its version stays (W2-32c)
	if err = c.ports.Tasks.UpdateTask(ctx, out.Task); err != nil {
		return nil, nil, err
	}
	e := &domain.Event{Action: ch.op, Entity: domain.EntityAttachment, EntityID: a.ID, Changes: changes, Reason: ch.reason}
	return out, []effect{{event: e, task: &out.Task}}, nil
}
