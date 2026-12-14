package ops

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskDrop closes a task that will not be worked (T-22, P-18).
const OpTaskDrop = domain.OpTaskDrop

// TaskDrop is what task.drop takes: the task by id or key, the resolution with the other task for
// duplicate and superseded, and the reason, which a drop requires (E-4). cascade and force come
// with the tasks that build parents' cascades and claims (decision W2-36a).
type TaskDrop struct {
	Task   string           `json:"task"`
	Drop   domain.DropInput `json:"drop"`
	Reason *string          `json:"reason,omitempty"`
}

// DropTask moves a task from any open status to dropped with its resolution (T-22); nothing is
// deleted (PQ-2). duplicate and superseded relate it to the other task (02#7), with an event about
// the link after the one about the task, which carries the new version.
func (c *Core) DropTask(ctx context.Context, caller domain.Caller, in TaskDrop) (domain.Task, error) {
	t, err := write(ctx, c, caller, writeOp[TaskDrop, *domain.Task]{
		op: OpTaskDrop, in: in,
		validate: func(in TaskDrop) error { return domain.CheckDrop(in.Drop, in.Reason) },
		body:     c.dropTask(caller.ActorID),
	})
	if err != nil {
		return domain.Task{}, err
	}
	return *t, nil
}

func (c *Core) dropTask(by uuid.UUID) func(context.Context, TaskDrop, time.Time) (*domain.Task, []effect, error) {
	return func(ctx context.Context, in TaskDrop, now time.Time) (*domain.Task, []effect, error) {
		before, err := c.taskForUpdate(ctx, in.Task)
		if err != nil {
			return nil, nil, err
		}
		step, err := domain.Transit(&before, domain.Move{Op: OpTaskDrop, Note: in.Reason, Resolution: in.Drop.Resolution})
		if err == nil {
			err = c.childrenClosed(ctx, before.ID)
		}
		var link *domain.Event
		if err == nil {
			link, err = c.dropLink(ctx, before.ID, in, by, now)
		}
		if err != nil {
			return nil, nil, err
		}
		t := before
		domain.ApplyStep(&t, step, now)
		t.Version, t.UpdatedAt, t.LastActivityAt = before.Version+1, now, now
		if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
			return nil, nil, err
		}
		from, to := before.Status, t.Status
		e := &domain.Event{
			Action: OpTaskDrop, Entity: domain.EntityTask, EntityID: t.ID, Changes: domain.TaskChanges(&before, &t),
			FromStatus: &from, ToStatus: &to, Reason: in.Reason,
		}
		effects := []effect{{event: e, task: &t}}
		if link != nil {
			effects = append(effects, effect{event: link, task: &t})
		}
		return &t, effects, nil
	}
}

// childrenClosed is PC-4: a parent with an open child is not dropped (cascade comes later, W2-36a).
func (c *Core) childrenClosed(ctx context.Context, parent uuid.UUID) error {
	q := TaskListQuery{Query: domain.TaskQuery{Filter: domain.TaskFilter{Parent: &parent}, Sort: domain.TaskSort{Key: domain.SortOrder}}, Limit: 20} // 05#13: at most 20 named
	open, err := c.ports.Tasks.ListTasks(ctx, q)
	if err != nil || len(open) == 0 {
		return err
	}
	prefix, err := c.keyPrefix(ctx)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(open))
	for _, t := range open {
		keys = append(keys, domain.TaskKey(prefix, t.Number))
	}
	return &domain.RefusalError{Code: domain.CodeOpenChildren, Detail: "the task has open children; drop or close them first (PC-4): " + strings.Join(keys, ", ")}
}

// dropLink makes the link of a drop as duplicate or superseded (02#7) under the graph lock, as
// link.add does, and returns the event about it; none when the resolution names no other task or
// the link is there already (decision W2-36c).
func (c *Core) dropLink(ctx context.Context, dropped uuid.UUID, in TaskDrop, by uuid.UUID, now time.Time) (*domain.Event, error) {
	if in.Drop.OtherTask == nil {
		return nil, nil //nolint:nilnil // no other task: no link, which is not an error
	}
	other, err := c.task(ctx, *in.Drop.OtherTask)
	if err == nil {
		err = domain.CheckDropOther(dropped, other.ID)
	}
	if err == nil {
		err = c.ports.Links.LockGraph(ctx)
	}
	if err != nil {
		return nil, err
	}
	l, _ := domain.DropLink(in.Drop.Resolution, dropped, other.ID)
	switch _, err = c.ports.Links.FindLink(ctx, l.From, l.To, l.Kind); {
	case err == nil:
		return nil, nil //nolint:nilnil // the link is there already: nothing to write (W2-36c)
	case !errors.Is(err, ErrNotFound):
		return nil, err
	}
	l = domain.NewLink(domain.Link{ID: c.ports.IDs.New(), From: l.From, To: l.To, Kind: l.Kind, CreatedBy: by, CreatedAt: now})
	if err = c.ports.Links.InsertLink(ctx, l); err != nil {
		return nil, err
	}
	return &domain.Event{Action: OpTaskDrop, Entity: domain.EntityLink, EntityID: l.ID, Changes: domain.LinkChanges(l, false), Reason: in.Reason}, nil
}
