package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskMove places a task in the one order (OR-2, P-07).
const OpTaskMove = "task.move"

// TaskMove is what task.move takes: the task by id or key, where it goes, the version the caller
// read (OP-5, required by 04#5) and the event's reason.
type TaskMove struct {
	Task            string           `json:"task"`
	Move            domain.MoveInput `json:"move"`
	ExpectedVersion *int64           `json:"expected_version,omitempty"`
	Reason          *string          `json:"reason,omitempty"`
}

// MoveTask puts a task just before or after another task, or at the top or bottom of a band
// (OR-2): it takes the band of the task it is placed next to, and one event holds both changes.
// Only the moved task's ordinal changes, so no other task's place does. A task already there is
// not moved, and nothing is written.
func (c *Core) MoveTask(ctx context.Context, caller domain.Caller, in TaskMove) (domain.Task, error) {
	t, err := write(ctx, c, caller, writeOp[TaskMove, *domain.Task]{op: OpTaskMove, in: in, validate: checkTaskMove, body: c.moveTask})
	if err != nil {
		return domain.Task{}, err
	}
	return *t, nil
}

func checkTaskMove(in TaskMove) error {
	if err := domain.CheckMove(in.Move); err != nil {
		return err
	}
	if err := domain.RequireVersion(in.ExpectedVersion); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

func (c *Core) moveTask(ctx context.Context, in TaskMove, now time.Time) (*domain.Task, []effect, error) {
	before, err := c.taskForUpdate(ctx, in.Task)
	if err != nil {
		return nil, nil, err
	}
	if err = domain.CheckVersion(before.Version, in.ExpectedVersion); err != nil {
		return nil, nil, c.conflict(ctx, before.ID, *in.ExpectedVersion, err)
	}
	t := before
	if err = c.place(ctx, &t, in.Move); err != nil || (t.Priority == before.Priority && t.Ordinal == before.Ordinal) {
		return &before, nil, err
	}
	t.Version, t.UpdatedAt, t.LastActivityAt = before.Version+1, now, now
	if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
		return nil, nil, err
	}
	e := &domain.Event{Action: OpTaskMove, Entity: domain.EntityTask, EntityID: t.ID, Changes: domain.TaskChanges(&before, &t), Reason: in.Reason}
	return &t, []effect{{event: e, task: &t}}, nil
}

// place sets t's band and ordinal for the move, under the order's lock; t keeps both when it
// already sits there.
func (c *Core) place(ctx context.Context, t *domain.Task, m domain.MoveInput) error {
	if err := c.ports.Tasks.LockOrder(ctx); err != nil {
		return err
	}
	band, lo, hi, err := c.gap(ctx, t, m)
	if err != nil {
		return err
	}
	if t.Priority == band && lo < t.Ordinal && (hi == "" || t.Ordinal < hi) {
		return nil
	}
	o, err := domain.OrdinalBetween(lo, hi)
	t.Priority, t.Ordinal = band, o
	return err
}

// gap is the band and the two ordinals, leaving t out, that the move puts t between; "" for
// the band's edge.
func (c *Core) gap(ctx context.Context, t *domain.Task, m domain.MoveInput) (domain.Priority, string, string, error) {
	tasks := c.ports.Tasks
	switch {
	case m.Top != nil:
		hi, err := tasks.OrdinalNext(ctx, *m.Top, "", true, t.ID)
		return *m.Top, "", hi, err
	case m.Bottom != nil:
		lo, err := tasks.OrdinalNext(ctx, *m.Bottom, "", false, t.ID)
		return *m.Bottom, lo, "", err
	}
	ref, after := m.Before, m.After != nil
	if after {
		ref = m.After
	}
	other, err := c.task(ctx, *ref)
	if err == nil {
		err = domain.CheckMoveNextTo(t.ID, other.ID, m)
	}
	if err != nil {
		return "", "", "", err
	}
	next, err := tasks.OrdinalNext(ctx, other.Priority, other.Ordinal, after, t.ID)
	if after {
		return other.Priority, other.Ordinal, next, err
	}
	return other.Priority, next, other.Ordinal, err
}
