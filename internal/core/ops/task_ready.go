package ops

import (
	"context"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskReady moves a task from inbox to ready, or to needs_owner while its approval is pending
// (T-02, T-03).
const OpTaskReady = domain.OpTaskReady

// TaskReady is what task.ready takes: the task by id or key and the event's reason, which is
// optional.
type TaskReady struct {
	Task   string  `json:"task"`
	Reason *string `json:"reason,omitempty"`
}

// ReadyTask moves an inbox task to ready when the ready rule holds (T-02), or to needs_owner, reason
// approval, while it needs an approval it has not had (T-03, AP-1). Otherwise it is refused
// not_ready, listing each unmet condition of the rule (02#13.2).
func (c *Core) ReadyTask(ctx context.Context, caller domain.Caller, in TaskReady) (domain.Task, error) {
	return transit(ctx, c, caller, mover[TaskReady]{
		op: OpTaskReady, in: in, task: in.Task, reason: in.Reason,
		validate: func(in TaskReady) error { return domain.CheckReason(in.Reason) },
		move: func(ctx context.Context, t *domain.Task) (domain.Move, error) {
			m := domain.Move{Op: OpTaskReady}
			if t.Status != domain.StatusInbox {
				return m, nil // the table refuses it before the rule is read
			}
			var err error
			m.Facts, err = c.readyFacts(ctx, t)
			return m, err
		},
	})
}
