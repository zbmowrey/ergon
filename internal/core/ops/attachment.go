package ops

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// AttachmentAdd is what attachment.add takes: the task by id or key, the reference, and the
// event's reason.
type AttachmentAdd struct {
	Task       string                 `json:"task"`
	Attachment domain.AttachmentInput `json:"attachment"`
	Reason     *string                `json:"reason,omitempty"`
}

// AttachmentAdded is attachment.add's answer: the attachment as stored and the task it is on.
type AttachmentAdded struct {
	Attachment domain.Attachment `json:"attachment"`
	Task       domain.Task       `json:"task"`
}

// AddAttachment keeps a reference on a task (P-12): of a kind, with the fields that kind needs
// in the form it needs (02#9). Nothing it names is fetched. A task holds at most
// domain.AttachmentsMax attachments (AT-1). A closed task accepts it (F-3); the task's version
// does not move, since the call adds a row (04#5).
func (c *Core) AddAttachment(ctx context.Context, caller domain.Caller, in AttachmentAdd) (AttachmentAdded, error) {
	out, err := write(ctx, c, caller, writeOp[AttachmentAdd, *AttachmentAdded]{
		op: OpAttachmentAdd, in: in, validate: checkAttachmentAdd, body: c.addAttachment(caller.ActorID),
	})
	if err != nil {
		return AttachmentAdded{}, err
	}
	return *out, nil
}

func checkAttachmentAdd(in AttachmentAdd) error {
	if err := domain.CheckAttachment(in.Attachment); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

func (c *Core) addAttachment(by uuid.UUID) func(context.Context, AttachmentAdd, time.Time) (*AttachmentAdded, []effect, error) {
	return func(ctx context.Context, in AttachmentAdd, now time.Time) (*AttachmentAdded, []effect, error) {
		t, err := c.taskForUpdate(ctx, in.Task)
		if err != nil {
			return nil, nil, err
		}
		if err = c.roomOnTask(ctx, t.ID); err != nil {
			return nil, nil, err
		}
		a := domain.NewAttachment(c.ports.IDs.New(), t.ID, by, in.Attachment, now)
		if err = c.ports.Attachments.InsertAttachment(ctx, a); err != nil {
			return nil, nil, err
		}
		t.LastActivityAt = now // the task's last event "or anything on it" (02#4.9); the version stays (CM-4's rule)
		if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
			return nil, nil, err
		}
		e := &domain.Event{
			Action: OpAttachmentAdd, Entity: domain.EntityAttachment, EntityID: a.ID,
			Changes: domain.AttachmentChanges(a), Reason: in.Reason,
		}
		out := &AttachmentAdded{Attachment: a, Task: t}
		return out, []effect{{event: e, task: &out.Task}}, nil
	}
}

// roomOnTask refuses a new attachment on a task that holds AT-1's most; removed ones do not count.
func (c *Core) roomOnTask(ctx context.Context, task uuid.UUID) error {
	held, err := c.ports.Attachments.ListAttachments(ctx, AttachmentQuery{Task: task, Limit: domain.AttachmentsMax})
	if err != nil || len(held) < domain.AttachmentsMax {
		return err
	}
	return &domain.RefusalError{
		Code: domain.CodeLimitExceeded, Detail: "the task holds the most attachments it may",
		Limit: "attachments_per_task", Max: domain.AttachmentsMax,
	}
}
