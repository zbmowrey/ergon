package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// task.delete hides a closed task from every list, board and count; task.restore brings it back
// (02#13.7, DL-1 to DL-4). Both are admin's, on REST and the dashboard only (MCP-16).
const (
	OpTaskDelete  = domain.OpTaskDelete
	OpTaskRestore = domain.OpTaskRestore
)

// TaskDeletion is what task.delete and task.restore take: the task by id or key, and the reason,
// which a delete requires (E-4) and a restore may give.
type TaskDeletion struct {
	Task   string  `json:"task"`
	Reason *string `json:"reason,omitempty"`
}

// DeleteTask sets deleted_at on a done or dropped task (DL-1). Deleting a deleted task changes
// nothing and writes no event (DL-3).
func (c *Core) DeleteTask(ctx context.Context, caller domain.Caller, in TaskDeletion) (domain.Task, error) {
	return c.setDeleted(ctx, caller, OpTaskDelete, in, domain.DeleteTask)
}

// RestoreTask clears deleted_at (DL-3). Restoring a live task changes nothing and writes no event.
func (c *Core) RestoreTask(ctx context.Context, caller domain.Caller, in TaskDeletion) (domain.Task, error) {
	return c.setDeleted(ctx, caller, OpTaskRestore, in, domain.RestoreTask)
}

// setDeleted runs one of the pair: the task locked, the change decided by the domain, and when it
// changed, the row stored at its next version with one event on the task.
func (c *Core) setDeleted(
	ctx context.Context, caller domain.Caller, op string, in TaskDeletion,
	change func(domain.Task, time.Time) (domain.Task, bool, error),
) (domain.Task, error) {
	out, err := write(ctx, c, caller, writeOp[TaskDeletion, *domain.Task]{
		op: op, in: in,
		validate: func(in TaskDeletion) error {
			if op == OpTaskDelete && in.Reason == nil {
				return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the delete is not valid", Fields: []domain.FieldProblem{
					{Field: argReason, Code: domain.FieldRequired, Problem: "is required: why the task is deleted"},
				}}
			}
			return domain.CheckReason(in.Reason)
		},
		body: underGraph(c, func(TaskDeletion) bool { return op == OpTaskRestore }, func(ctx context.Context, in TaskDeletion, now time.Time) (*domain.Task, []effect, error) {
			before, err := c.taskForUpdate(ctx, in.Task)
			if err != nil {
				return nil, nil, err
			}
			t, changed, err := change(before, now)
			if err == nil && changed && op == OpTaskRestore {
				err = c.underOpen(ctx, &t, t.Status) // it may have been reopened while it was deleted
			}
			if err != nil || !changed {
				return &before, nil, err
			}
			t.Version, t.UpdatedAt, t.LastActivityAt = before.Version+1, now, now
			if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
				return nil, nil, err
			}
			e := &domain.Event{Action: op, Entity: domain.EntityTask, EntityID: t.ID, Changes: domain.TaskChanges(&before, &t), Reason: in.Reason}
			return &t, []effect{{event: e, task: &t}}, nil
		}),
	})
	if err != nil {
		return domain.Task{}, err
	}
	return *out, nil
}
