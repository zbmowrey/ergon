package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// task.ready moves a task from inbox to ready, or to needs_owner while its approval is pending
// (T-02, T-03); task.decide_approval is the owner's answer to that wait (AP-2: T-13, T-14).
const (
	OpTaskReady          = domain.OpTaskReady
	OpTaskDecideApproval = domain.OpTaskDecideApproval
)

// The two answers task.decide_approval takes.
const (
	DecisionApproved = "approved"
	DecisionDeclined = "declined"
)

// TaskReady is what task.ready takes: the task by id or key and the event's reason, which is
// optional.
type TaskReady struct {
	Task   string  `json:"task"`
	Reason *string `json:"reason,omitempty"`
}

// TaskDecideApproval is what task.decide_approval takes: the task, the decision (approved or
// declined), the owner's note, kept as the status note, and the event's reason.
type TaskDecideApproval struct {
	ExpectedVersion *int64  `json:"expected_version,omitempty"`
	Task            string  `json:"task"`
	Decision        string  `json:"decision"`
	Note            *string `json:"note,omitempty"`
	Reason          *string `json:"reason,omitempty"`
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

// DecideApproval records the owner's decision on a task waiting in needs_owner (AP-2). Approved sets
// approved_at and approved_by (the owner when relayed, A-3) and moves the task on as rule Q-3 says:
// to ready while the ready rule holds, else inbox (T-13). Declined moves it to inbox, reason
// approval_declined, with the owner's note (T-14).
func (c *Core) DecideApproval(ctx context.Context, caller domain.Caller, in TaskDecideApproval) (domain.Task, error) {
	approved := in.Decision == DecisionApproved
	return transit(ctx, c, caller, mover[TaskDecideApproval]{
		op: OpTaskDecideApproval, in: in, task: in.Task, reason: in.Reason,
		validate: checkDecision,
		move: func(ctx context.Context, t *domain.Task) (domain.Move, error) {
			m := domain.Move{Op: OpTaskDecideApproval, Approved: approved, Note: in.Note}
			if err := checkReviewed(t.Version, in.ExpectedVersion); err != nil {
				return m, err
			}
			if t.Status == domain.StatusNeedsOwner && !domain.ApprovalWait(t) { // it waits on a question, not an approval (W4-06d)
				return m, &domain.RefusalError{
					Code: domain.CodeInvalidTransition, Status: t.Status, Allowed: domain.AllowedFrom(t.Status),
					Detail: "no approval is pending: the task waits for the answer to a question",
				}
			}
			if t.Status != domain.StatusNeedsOwner {
				return m, nil
			}
			err := c.ownerPasskey(ctx, caller, approvalIntent(t, in), c.now())
			if err != nil || !approved {
				return m, err
			}
			m.Facts, err = c.readyFacts(ctx, t)
			return m, err
		},
		apply: func(t *domain.Task, now time.Time) {
			if !approved {
				return
			}
			by := caller.ActorID
			if caller.OnBehalfOf != "" {
				by = domain.OwnerActorID()
			}
			at := domain.StorageTime(now)
			t.ApprovedAt, t.ApprovedBy = &at, &by
		},
	})
}

// checkReviewed runs with the task locked, including when passkeys are off.
func checkReviewed(current int64, reviewed *int64) error {
	const detail = "Review the current brief and send its task version as expected_version."
	if reviewed == nil || *reviewed == 0 {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: detail, Fields: []domain.FieldProblem{
			{Field: domain.FieldExpectedVersion, Code: domain.FieldRequired, Problem: detail},
		}}
	}
	if *reviewed != current {
		// Withhold the replacement version. A decision requires a fresh review.
		return &domain.RefusalError{Code: domain.CodeVersionConflict, Detail: detail}
	}
	return nil
}

func checkDecision(in TaskDecideApproval) error {
	if in.Decision != DecisionApproved && in.Decision != DecisionDeclined {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the decision is not valid", Fields: []domain.FieldProblem{
			{Field: "decision", Code: domain.FieldNotAllowed, Problem: "must be approved or declined"},
		}}
	}
	if err := domain.CheckReason(in.Note); err != nil {
		r, _ := domain.RefusalOf(err)
		r.Fields[0].Field = argNote
		return r
	}
	return domain.CheckReason(in.Reason)
}
