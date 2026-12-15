package ops

import (
	"cmp"
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttemptNudge is attempt.nudge (CL-12): a dispatcher records that it probed or nudged a silent holder.
const OpAttemptNudge = domain.OpAttemptNudge

const argKind = "kind"

// The two kinds of nudge (CL-12).
const (
	NudgeProbe = "probe"
	NudgeNudge = "nudge"
)

// nudgeNoteMax leaves room in the event's reason for the kind and a colon.
const nudgeNoteMax = domain.LineMax - len(NudgeProbe) - 2

// AttemptNudge is what attempt.nudge takes: the attempt, the kind (probe or nudge) and a note.
type AttemptNudge struct {
	Attempt string  `json:"attempt"`
	Kind    string  `json:"kind"`
	Note    *string `json:"note,omitempty"`
	// Reason is OP-7's reason, which every write takes: with no note it is the note.
	Reason *string `json:"reason,omitempty"`
}

// NudgeAttempt is attempt.nudge (CL-12, C-13 criterion 2): the attempt's nudge count goes up by one
// and its last nudge time is set; an event on the task records the kind, the note and the time.
// Ergon does nothing else: giving up is the dispatcher's task.block with no_response.
func (c *Core) NudgeAttempt(ctx context.Context, caller domain.Caller, in AttemptNudge) (AttemptAnswer, error) {
	return attemptWrite(ctx, c, caller, attemptOp[AttemptNudge]{
		op: OpAttemptNudge, in: in, ref: in.Attempt, validate: checkNudge,
		body: func(ctx context.Context, h *held, now time.Time) ([]effect, error) {
			before := h.attempt
			h.attempt.Nudge(now)
			if err := c.ports.Attempts.UpdateAttempt(ctx, h.attempt); err != nil {
				return nil, err
			}
			reason := in.Kind
			if words := cmp.Or(in.Note, in.Reason); words != nil {
				reason += ": " + *words
			}
			e := &domain.Event{
				Action: OpAttemptNudge, Entity: domain.EntityAttempt, EntityID: h.attempt.ID, AttemptID: &h.attempt.ID,
				Changes: domain.NudgeChanges(&before, &h.attempt), Reason: &reason,
			}
			return []effect{{event: e, task: &h.task}}, nil
		},
	})
}

func checkNudge(in AttemptNudge) error {
	var p []domain.FieldProblem
	switch in.Kind {
	case NudgeProbe, NudgeNudge:
	case "":
		p = append(p, domain.FieldProblem{Field: argKind, Code: domain.FieldRequired, Problem: "is required: probe or nudge"})
	default:
		p = append(p, domain.FieldProblem{Field: argKind, Code: domain.FieldNotAllowed, Problem: "must be probe or nudge"})
	}
	if in.Note != nil && (len([]rune(*in.Note)) > nudgeNoteMax || *in.Note == "") {
		p = append(p, domain.FieldProblem{Field: "note", Code: domain.FieldTooLong, Problem: "must be 1 to 493 characters", Max: int64(nudgeNoteMax)})
	}
	if in.Reason != nil && (len([]rune(*in.Reason)) > nudgeNoteMax || *in.Reason == "") {
		p = append(p, domain.FieldProblem{Field: "reason", Code: domain.FieldTooLong, Problem: "must be 1 to 493 characters", Max: int64(nudgeNoteMax)})
	}
	if err := checkAttemptCall(AttemptCall{Attempt: in.Attempt}); err != nil {
		return err
	}
	if len(p) == 0 {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the nudge is not valid", Fields: p}
}
