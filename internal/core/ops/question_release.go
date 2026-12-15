package ops

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// releaseWaiting is Q-4: an attempt waiting for the owner is released and its task stays in
// needs_owner, to go to ready when the wait ends (resume_status ready); the next attempt's bundle holds
// the questions and their answers. Someone else's waiting attempt is ended only with force (F-1).
func (h *held) releaseWaiting(ctx context.Context, c *Core, in AttemptRelease, by uuid.UUID, now time.Time) ([]effect, error) {
	if !h.byActor && !in.Force {
		return nil, &domain.RefusalError{Code: domain.CodeTaskHeld, Detail: "someone else holds the task; force ends their attempt"}
	}
	outcome := domain.OutcomeReleased
	if !h.byActor {
		outcome = domain.OutcomeCancelled
	}
	h.attempt.End(outcome, by, in.Reason, now)
	if err := c.ports.Attempts.UpdateAttempt(ctx, h.attempt); err != nil {
		return nil, err
	}
	h.task.ResumeStatus, h.task.CurrentAttemptID = new(domain.StatusReady), nil
	h.task.Version, h.task.UpdatedAt, h.task.LastActivityAt = h.before.Version+1, now, now
	if err := c.ports.Tasks.UpdateTask(ctx, h.task); err != nil {
		return nil, err
	}
	e := &domain.Event{ // no change of status: the event names none (02#12)
		Action: OpAttemptRelease, Entity: domain.EntityTask, EntityID: h.task.ID, AttemptID: &h.attempt.ID,
		Changes: domain.TaskChanges(&h.before, &h.task), Reason: in.Reason,
	}
	return []effect{{event: e, task: &h.task}}, nil
}
