package ops

import (
	"context"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// task.unready sends a ready task back to inbox (T-04); task.block stops a task with a reason
// (T-20); task.unblock lets it go on (T-21).
const (
	OpTaskUnready = domain.OpTaskUnready
	OpTaskBlock   = domain.OpTaskBlock
	OpTaskUnblock = domain.OpTaskUnblock
)

// argReason is the argument that carries a write's reason (OP-7).
const argReason = "reason"

// argNote is the argument that carries a decision's or a review's note.
const argNote = "note"

// TaskUnready is what task.unready takes: the task by id or key, the event's reason, which is
// optional, and force, which takes a held task from its holder (F-1).
type TaskUnready struct {
	Task   string  `json:"task"`
	Reason *string `json:"reason,omitempty"`
	Force  bool    `json:"force,omitempty"`
}

// TaskBlock is what task.block takes: the task, the reason (required), its code (manual, the
// default, or no_response), what the task waits for, and force, which takes a held task from its
// holder: the owner's "stop" (F-1).
type TaskBlock struct {
	Task       string  `json:"task"`
	Reason     *string `json:"reason,omitempty"`
	ReasonCode *string `json:"reason_code,omitempty"`
	BlockedOn  *string `json:"blocked_on,omitempty"`
	Force      bool    `json:"force,omitempty"`
}

// TaskUnblock is what task.unblock takes: the task and the event's reason, which is optional.
type TaskUnblock struct {
	Task   string  `json:"task"`
	Reason *string `json:"reason,omitempty"`
}

// UnreadyTask moves a ready task back to inbox, reason unreadied (T-04).
func (c *Core) UnreadyTask(ctx context.Context, caller domain.Caller, in TaskUnready) (domain.Task, error) {
	return transit(ctx, c, caller, mover[TaskUnready]{
		op: OpTaskUnready, in: in, task: in.Task, reason: in.Reason,
		validate: func(in TaskUnready) error { return domain.CheckReason(in.Reason) },
		move: func(_ context.Context, _ *domain.Task) (domain.Move, error) {
			return domain.Move{Op: OpTaskUnready, Note: in.Reason}, nil
		},
		takes: true, force: in.Force,
	})
}

// BlockTask moves an inbox or ready task to blocked with the reason, its code and what it waits
// for; it resumes to inbox if it came from there, else ready (T-20).
func (c *Core) BlockTask(ctx context.Context, caller domain.Caller, in TaskBlock) (domain.Task, error) {
	return transit(ctx, c, caller, mover[TaskBlock]{
		op: OpTaskBlock, in: in, task: in.Task, reason: in.Reason,
		validate: checkBlock,
		move: func(_ context.Context, _ *domain.Task) (domain.Move, error) {
			m := domain.Move{Op: OpTaskBlock, Note: in.Reason, BlockedOn: in.BlockedOn}
			if in.ReasonCode != nil {
				m.Code = domain.StatusReason(*in.ReasonCode)
			}
			return m, nil
		},
		takes: true, force: in.Force,
	})
}

// UnblockTask moves a blocked task to its resume status, reason unblocked: to ready only while the
// ready rule holds, else inbox (T-21).
func (c *Core) UnblockTask(ctx context.Context, caller domain.Caller, in TaskUnblock) (domain.Task, error) {
	return transit(ctx, c, caller, mover[TaskUnblock]{
		op: OpTaskUnblock, in: in, task: in.Task, reason: in.Reason,
		validate: func(in TaskUnblock) error { return domain.CheckReason(in.Reason) },
		move: func(ctx context.Context, t *domain.Task) (domain.Move, error) {
			m := domain.Move{Op: OpTaskUnblock, Note: in.Reason}
			if t.Status != domain.StatusBlocked {
				return m, nil // the table refuses it before the rule is read
			}
			var err error
			m.Facts, err = c.readyFacts(ctx, t)
			return m, err
		},
	})
}

// checkBlock refuses a block with no reason or a blank one (E-4), or a blocked_on the field table
// refuses (02#4.4: text, at most 500 characters).
func checkBlock(in TaskBlock) error {
	if in.Reason == nil {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the block is not valid", Fields: []domain.FieldProblem{
			{Field: argReason, Code: domain.FieldRequired, Problem: "is required: why the task is stopped"},
		}}
	}
	if err := domain.CheckReason(in.Reason); err != nil {
		return err
	}
	if in.BlockedOn == nil {
		return nil
	}
	f, _ := domain.FieldNamed("blocked_on")
	if p := f.Check(*in.BlockedOn); p != nil {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the block is not valid", Fields: []domain.FieldProblem{*p}}
	}
	return nil
}
