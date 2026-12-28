package ops

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAdminRedact replaces private content stored by mistake with a marker, in its row and in every
// event that held it (E-7, S-06): admin, on REST and the dashboard (MCP-16).
const OpAdminRedact = "admin.redact"

// ErrRedacted is what attachment.download returns for a file whose bytes a redaction destroyed:
// REST answers it 410 redacted (04#9).
var ErrRedacted = errors.New("ops: the file's bytes were redacted")

// RedactInput is what admin.redact takes: the row by entity and id, its field, and the reason E-4
// requires.
type RedactInput struct {
	Entity domain.Entity `json:"entity"`
	ID     string        `json:"id"`
	Field  string        `json:"field"`
	Reason *string       `json:"reason,omitempty"`
}

// Redaction is admin.redact's answer (04#6): the row, the field and the seq of the redaction's
// event.
type Redaction struct {
	Entity   domain.Entity `json:"entity"`
	ID       uuid.UUID     `json:"id"`
	Field    string        `json:"field"`
	EventSeq int64         `json:"event_seq"`
}

// redacted is the body's answer: the redaction, the task its event is on (nil for a run, which has
// none) and that event, whose seq the pipeline sets. It is kept for a replay as the Redaction.
type redacted struct {
	r     Redaction
	task  *domain.Task
	event *domain.Event
	// What an approval ended by the redaction changed: its fields, and the task's status.
	lapsed   []domain.Change
	from, to *domain.Status
}

func (x *redacted) result() Redaction {
	if x.event != nil {
		x.r.EventSeq = x.event.Seq
	}
	return x.r
}

// MarshalJSON keeps the answer for a replay as the Redaction with its seq.
func (x *redacted) MarshalJSON() ([]byte, error) { return json.Marshal(x.result()) }

// UnmarshalJSON reads a kept answer back.
func (x *redacted) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &x.r) }

// Redact replaces one field of one task, comment, attachment or run with the marker in its row and in
// every event about that row that held it; a file's content is its bytes, which are deleted (E-7).
// One admin.redact event, on the row's task when it has one, records who, when, which field and why, without the
// value. It always writes that event, even when the row's field is already null or the marker:
// the field's old values may still sit in the events (decision W3-09b).
func (c *Core) Redact(ctx context.Context, caller domain.Caller, in RedactInput) (Redaction, error) {
	out, err := write(ctx, c, caller, writeOp[RedactInput, *redacted]{
		op: OpAdminRedact, in: in,
		validate: func(in RedactInput) error { return domain.CheckRedaction(in.Entity, in.Field, in.Reason) },
		body: func(ctx context.Context, in RedactInput, now time.Time) (*redacted, []effect, error) {
			redact := c.redactRow
			if in.Entity == domain.EntityRun {
				redact = c.redactRun
			}
			x, err := redact(ctx, in, now)
			if err != nil {
				return nil, nil, err
			}
			if err = c.ports.Events.RedactEvents(ctx, in.Entity, x.r.ID, in.Field); err != nil {
				return nil, nil, err
			}
			x.event = &domain.Event{Action: OpAdminRedact, Entity: in.Entity, EntityID: x.r.ID, Changes: append(domain.RedactionChanges(in.Field), x.lapsed...), Reason: in.Reason}
			x.event.FromStatus, x.event.ToStatus = x.from, x.to
			return x, []effect{{event: x.event, task: x.task}}, nil
		},
	})
	if err != nil {
		return Redaction{}, err
	}
	return out.result(), nil
}

// redactRow replaces the field in the row under its task's lock and writes the task: a task's
// field moves its version (E-1); a comment or attachment is a row on the task, whose version stays
// (W2-32c).
func (c *Core) redactRow(ctx context.Context, in RedactInput, now time.Time) (*redacted, error) {
	x := &redacted{r: Redaction{Entity: in.Entity, Field: in.Field}}
	taskRef, save, err := c.redactOnTask(ctx, in, now, x)
	if err != nil {
		return nil, err
	}
	t, err := c.taskForUpdate(ctx, taskRef)
	if err != nil {
		return nil, err
	}
	if in.Entity == domain.EntityTask {
		x.r.ID = t.ID
		if err = c.redactTask(&t, in.Field, now, x); err != nil {
			return nil, err
		}
		t.Version++
		t.UpdatedAt = now
	} else if err = save(ctx); err != nil {
		return nil, err
	}
	t.LastActivityAt = now
	if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
		return nil, err
	}
	x.task = &t
	return x, nil
}

// redactTask redacts the task's field. That ends an approval the field was part of: the
// text the owner approved is gone (02#11.1, PK-5). While someone works on a signed approval it is refused, as
// any change of the text is. Only the approval's fields go into the event, so the redacted value does not
// come back with them.
func (c *Core) redactTask(t *domain.Task, field string, now time.Time, x *redacted) error {
	was := *t
	domain.RedactTask(t, field)
	changed := domain.Changed(&was, t)
	signed := c.ports.PasskeyRequired && t.RequiresApproval && t.ApprovedAt != nil && domain.ApprovalCovers(changed)
	if !signed && !domain.ApprovalLapses(t, changed) {
		return nil
	}
	if signed && (t.CurrentAttemptID != nil || t.Status == domain.StatusInReview) {
		return &domain.RefusalError{
			Code: domain.CodeTaskHeld, Detail: "someone works on this text with the owner's approval: take the task back first (task.unready with force; in review, review.request_changes and then task.unready), then redact",
		}
	}
	before := *t
	if err := lapse(t, true, now); err != nil {
		return err
	}
	x.lapsed = domain.TaskChanges(&before, t)
	if t.Status != before.Status {
		x.from, x.to = &before.Status, &t.Status
	}
	return nil
}

// redactRun replaces the field in the run, ended or not, under the lock its reports take (RU-7).
func (c *Core) redactRun(ctx context.Context, in RedactInput, _ time.Time) (*redacted, error) {
	missing := &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityRun, Detail: "no run " + in.ID}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, missing
	}
	if err = c.ports.Runs.LockRuns(ctx); err != nil {
		return nil, err
	}
	r, err := c.ports.Runs.Run(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, missing
	}
	if err != nil {
		return nil, err
	}
	return &redacted{r: Redaction{Entity: in.Entity, ID: id, Field: in.Field}}, c.ports.Runs.RedactRun(ctx, domain.RedactRun(r, in.Field))
}

// redactOnTask finds the comment or attachment in names and returns its task and the write that
// redacts it, the row's id set on x; a task names itself and needs no other write.
func (c *Core) redactOnTask(ctx context.Context, in RedactInput, now time.Time, x *redacted) (string, func(context.Context) error, error) {
	if in.Entity == domain.EntityComment {
		cm, err := c.comment(ctx, in.ID)
		if err != nil {
			return "", nil, err
		}
		x.r.ID = cm.ID
		cm.Body = domain.RedactedMarker
		return cm.TaskID.String(), func(ctx context.Context) error { return c.ports.Comments.RedactComment(ctx, cm) }, nil
	}
	if in.Entity == domain.EntityAttachment {
		a, err := c.attachment(ctx, in.ID)
		if err != nil {
			return "", nil, err
		}
		x.r.ID = a.ID
		a = domain.RedactAttachment(a, in.Field, now)
		return a.TaskID.String(), func(ctx context.Context) error { return c.ports.Attachments.RedactAttachment(ctx, a) }, nil
	}
	return in.ID, nil, nil
}

// comment reads one comment by its id; anything else is not_found.
func (c *Core) comment(ctx context.Context, ref string) (domain.Comment, error) {
	missing := &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityComment, Detail: "no comment " + ref}
	id, err := uuid.Parse(ref)
	if err != nil {
		return domain.Comment{}, missing
	}
	cm, err := c.ports.Comments.Comment(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return domain.Comment{}, missing
	}
	return cm, err
}
