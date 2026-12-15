package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttemptRecordUsage is attempt.record_usage (C-19): what an attempt cost, after its finish or at any time.
const OpAttemptRecordUsage = domain.OpAttemptRecordUsage

// AttemptUsage is what attempt.record_usage takes: the attempt and the figures to set (02#10.3). A
// figure not sent stays as it was, empty if it never was set.
type AttemptUsage struct {
	Attempt string `json:"attempt"`
	domain.Usage
	Reason *string `json:"reason,omitempty"`
}

// RecordUsage is attempt.record_usage (C-19): the figures named are stored on the attempt, open or
// ended, by its actors or a Producer; one set already is replaced and the event keeps the old one;
// the same figures again change nothing, write no event and so are not added twice.
func (c *Core) RecordUsage(ctx context.Context, caller domain.Caller, in AttemptUsage) (AttemptAnswer, error) {
	return attemptWrite(ctx, c, caller, attemptOp[AttemptUsage]{
		op: OpAttemptRecordUsage, in: in, ref: in.Attempt, validate: checkUsageCall,
		body: func(ctx context.Context, h *held, _ time.Time) ([]effect, error) {
			before := h.attempt
			if !h.attempt.Record(in.Usage) {
				return nil, nil
			}
			if err := c.ports.Attempts.UpdateAttempt(ctx, h.attempt); err != nil {
				return nil, err
			}
			e := &domain.Event{
				Action: OpAttemptRecordUsage, Entity: domain.EntityAttempt, EntityID: h.attempt.ID, AttemptID: &h.attempt.ID,
				Changes: domain.UsageChanges(&before, &h.attempt), Reason: in.Reason,
			}
			return []effect{{event: e, task: &h.task}}, nil
		},
	})
}

func checkUsageCall(in AttemptUsage) error {
	if err := checkAttemptCall(AttemptCall{Attempt: in.Attempt}); err != nil {
		return err
	}
	if err := domain.CheckReason(in.Reason); err != nil {
		return err
	}
	return domain.CheckUsage(in.Usage)
}
