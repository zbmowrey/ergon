package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttachmentUpdate changes an attachment's title, description or role (02#9).
const OpAttachmentUpdate = "attachment.update"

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

// changeAttachment applies change to the attachment ref under its task's lock, for the actor who
// added it or an admin, and writes the attachment and its event when anything changed.
func (c *Core) changeAttachment(ctx context.Context, caller domain.Caller, ch attachmentChange, now time.Time) (*AttachmentChanged, []effect, error) {
	a, err := c.attachment(ctx, ch.ref)
	if err != nil {
		return nil, nil, err
	}
	if a.AddedBy != caller.ActorID {
		admin, cerr := c.callerCan(ctx, caller, domain.CapAdmin)
		if cerr != nil {
			return nil, nil, cerr
		}
		if !admin {
			return nil, nil, &domain.RefusalError{Code: domain.CodeForbidden, Capability: domain.CapAdmin, Detail: "only the actor who added an attachment, or an admin, changes it"}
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
