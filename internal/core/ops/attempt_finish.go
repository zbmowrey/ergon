package ops

import (
	"context"
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttemptFinish hands in an attempt's result (C-09).
const OpAttemptFinish = domain.OpAttemptFinish

// AttemptFinish is what attempt.finish takes (04#6.1): the attempt, the outcome, the result fields
// of 02#10.2 (a list left out was not reported; an empty one says none), what a blocked task
// waits for, and the reason, which is the event's reason, the task's status_note and the
// attempt's end_note (08#7.2 REASON).
type AttemptFinish struct {
	Attempt   string               `json:"attempt"`
	Outcome   *string              `json:"outcome,omitempty"`
	Summary   *string              `json:"summary,omitempty"`
	Changed   []domain.ChangedFile `json:"changed"`
	Commits   []domain.CommitRef   `json:"commits"`
	Verified  *string              `json:"verified,omitempty"`
	Findings  []string             `json:"findings"`
	Next      *string              `json:"next,omitempty"`
	ResultRaw *string              `json:"result_raw,omitempty"`
	BlockedOn *string              `json:"blocked_on,omitempty"`
	Reason    *string              `json:"reason,omitempty"`
}

func (in AttemptFinish) result() domain.Result {
	return domain.Result{
		Summary: in.Summary, Changed: in.Changed, Commits: in.Commits, Verified: in.Verified, Findings: in.Findings,
		Next: in.Next, ResultRaw: in.ResultRaw,
	}
}

// FinishAttempt is attempt.finish (T-15 to T-17): the result is stored on the attempt, which ends,
// and the task goes to done (resolution completed), to in_review when it asks for review, or to
// blocked by the outcome. A claimed attempt starts by itself (T-06) and an expired one nobody took
// revives (CL-10), each step an event of its own before the finish's. Done needs verified when the
// task names a verification (R-2), and no open child: one can be filed once the attempt expired (PC-4).
func (c *Core) FinishAttempt(ctx context.Context, caller domain.Caller, in AttemptFinish) (AttemptAnswer, error) {
	return attemptWrite(ctx, c, caller, attemptOp[AttemptFinish]{
		op: OpAttemptFinish, in: in, ref: in.Attempt, closes: deref(in.Outcome) == string(domain.OutcomeDone),
		validate: func(in AttemptFinish) error {
			return errors.Join(checkAttemptCall(AttemptCall{Attempt: in.Attempt}), domain.CheckResult(in.Outcome, in.result(), in.BlockedOn, in.Reason))
		},
		body: func(ctx context.Context, h *held, now time.Time) ([]effect, error) {
			outcome := domain.AttemptOutcome(*in.Outcome) // validated
			if outcome == domain.OutcomeDone && h.task.Verification != nil && in.Verified == nil {
				return nil, &domain.RefusalError{
					Code: domain.CodeEvidenceRequired, Detail: "the task names a verification, so done needs verified: the commands run and what they showed (R-2)",
				}
			}
			steps, err := h.startForFinish(now)
			if err != nil {
				return nil, err
			}
			if outcome == domain.OutcomeDone && !h.task.ReviewRequired { // review.accept does both for a task in review (W4-04g)
				if err = c.finishable(ctx, h); err != nil {
					return nil, err
				}
				h.task.ResultAttemptID = &h.attempt.ID
			}
			h.attempt.Finish(outcome, in.result(), caller.ActorID, in.Reason, now)
			effects, err := h.move(ctx, c, domain.Move{Op: OpAttemptFinish, Outcome: outcome, Note: in.Reason, BlockedOn: in.BlockedOn, ByHolder: true}, now)
			if err != nil {
				return nil, err
			}
			e := effects[0].event
			e.Changes = append(e.Changes, domain.ResultChanges(&h.attempt)...)
			return append(steps, effects...), nil
		},
	})
}

// finishable is PC-4 for a finish that would close the task: no open child. The refusal names the
// holder's own way out beside the children's.
func (c *Core) finishable(ctx context.Context, h *held) error {
	err := c.childrenClosed(ctx, h.task.ID)
	if r, ok := domain.RefusalOf(err); ok {
		r.Detail += "; or hand in what you have as partial"
	}
	return err
}

// startForFinish brings the task to in_progress before its result moves it on: an expired attempt
// nobody took is revived (CL-10, T-10) and a claimed one starts (T-06). Each step is a change of its
// own, by its row's operation: the task's next version and one event (W4-04a).
func (h *held) startForFinish(now time.Time) ([]effect, error) {
	var steps []effect
	if h.revive {
		h.attempt.Revive(now, h.terms.lease)
		s, err := h.step(domain.Move{Op: OpAttemptHeartbeat, Started: h.attempt.StartedAt != nil}, now)
		if err != nil {
			return nil, err
		}
		steps = append(steps, s)
	}
	if h.task.Status != domain.StatusClaimed {
		return steps, nil
	}
	h.attempt.State, h.attempt.StartedAt = domain.AttemptRunning, new(domain.StorageTime(now))
	s, err := h.step(domain.Move{Op: OpAttemptStart, ByHolder: true}, now)
	return append(steps, s), err
}

// step takes the held task one row through the table as a change of its own: the next version and
// an event about it, kept on a copy of the task as it then was. The rows are written by the move
// that follows.
func (h *held) step(m domain.Move, now time.Time) (effect, error) {
	s, err := domain.Transit(&h.task, m)
	if err != nil {
		return effect{}, err
	}
	domain.ApplyStep(&h.task, s, now)
	h.task.CurrentAttemptID = &h.attempt.ID
	h.task.Version, h.task.UpdatedAt, h.task.LastActivityAt = h.before.Version+1, now, now
	then := h.task
	e := attemptEvent(m.Op, &h.before, &then, h.attempt.ID, nil)
	h.before = h.task
	return effect{event: e, task: &then}, nil
}
