package ops

import (
	"context"
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TaskUpdate is what task.update takes: the task by id or key, the fields to change by name (nil
// clears one, OP-6), the version the caller read (OP-5, checked when sent) and the event's reason.
type TaskUpdate struct {
	Task            string       `json:"task"`
	Fields          domain.Input `json:"fields"`
	ExpectedVersion *int64       `json:"expected_version,omitempty"`
	Reason          *string      `json:"reason,omitempty"`
}

// TaskUpdated is task.update's answer: the task as stored and the fields that changed, in table
// order (none when the input changed nothing, and then nothing was written).
type TaskUpdated struct {
	Task    domain.Task `json:"task"`
	Changed []string    `json:"changed"`
}

// UpdateTask changes the named fields of one task over the field table (P2-j): one event with each
// changed field before and after, and the version up by one. Fields only Ergon sets are refused
// (OP-6); the owner's words are write-once for agents (CheckOwnerWords).
func (c *Core) UpdateTask(ctx context.Context, caller domain.Caller, in TaskUpdate) (TaskUpdated, error) {
	out, err := write(ctx, c, caller, writeOp[TaskUpdate, *TaskUpdated]{
		op: OpTaskUpdate, in: in, validate: checkTaskUpdate, body: c.updateTask(caller),
	})
	if err != nil {
		return TaskUpdated{}, err
	}
	return *out, nil
}

func checkTaskUpdate(in TaskUpdate) error {
	if err := domain.CheckInput(in.Fields, domain.WriterProducer); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

// updateTask answers a pointer whose task the effect names, so it gets the event's seq (record).
func (c *Core) updateTask(caller domain.Caller) func(context.Context, TaskUpdate, time.Time) (*TaskUpdated, []effect, error) {
	return func(ctx context.Context, in TaskUpdate, now time.Time) (*TaskUpdated, []effect, error) {
		before, err := c.taskForUpdate(ctx, in.Task)
		if err != nil {
			return nil, nil, err
		}
		if err = domain.CheckVersion(before.Version, in.ExpectedVersion); err != nil {
			return nil, nil, err
		}
		if err = domain.CheckOwnerWords(&before, in.Fields, caller.ActorID == domain.OwnerActorID() || caller.OnBehalfOf != ""); err != nil {
			return nil, nil, err
		}
		t := before
		changed, err := domain.SetFields(&t, in.Fields, domain.WriterProducer)
		if err != nil || len(changed) == 0 {
			return &TaskUpdated{Task: before, Changed: []string{}}, nil, err
		}
		if err = c.updatable(ctx, before, t, now); err != nil {
			return nil, nil, err
		}
		t.Version, t.UpdatedAt, t.LastActivityAt = before.Version+1, now, now
		if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
			return nil, nil, err
		}
		e := &domain.Event{
			Action: OpTaskUpdate, Entity: domain.EntityTask, EntityID: t.ID,
			Changes: domain.TaskChanges(&before, &t), Reason: in.Reason,
		}
		out := &TaskUpdated{Task: t, Changed: changed}
		return out, []effect{{event: e, task: &out.Task}}, nil
	}
}

// updatable is fileable for a changed task: a new external_ref is free, a new lane takes tasks.
func (c *Core) updatable(ctx context.Context, before, after domain.Task, now time.Time) error {
	if after.ExternalRef != nil && (before.ExternalRef == nil || *before.ExternalRef != *after.ExternalRef) {
		if err := c.refFree(ctx, after.ExternalRef); err != nil {
			return err
		}
	}
	if after.Lane != nil && (before.Lane == nil || *before.Lane != *after.Lane) {
		if err := c.routable(ctx, after.Lane); err != nil {
			return err
		}
	}
	return c.addTags(ctx, after.Tags, now)
}

// taskForUpdate reads the task ref names under its row lock, with its key.
func (c *Core) taskForUpdate(ctx context.Context, ref string) (domain.Task, error) {
	t, err := c.task(ctx, ref)
	if err != nil {
		return domain.Task{}, err
	}
	locked, err := c.ports.Tasks.TaskForUpdate(ctx, t.ID)
	if errors.Is(err, ErrNotFound) {
		return domain.Task{}, noTask(ref)
	}
	locked.Key = t.Key
	return locked, err
}
