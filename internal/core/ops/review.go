package ops

import (
	"cmp"
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// review.accept and review.request_changes decide a task that waits in in_review (T-18, T-19; S-31).
const (
	OpReviewAccept         = domain.OpReviewAccept
	OpReviewRequestChanges = domain.OpReviewRequestChanges
)

// ReviewNote is what both review operations take: the task by id or key and the reviewer's note,
// which accept may leave out and request_changes requires, and the event's reason (OP-7), which
// defaults to the note. The note is the task's status note.
type ReviewNote struct {
	Task   string  `json:"task"`
	Note   *string `json:"note,omitempty"`
	Reason *string `json:"reason,omitempty"`
}

// AcceptReview moves an in_review task to done with resolution completed and the finished attempt
// as its result (T-18). A caller with produce alone may not accept the work of an attempt it holds
// or claimed (S-31 criterion 4); the owner, admin and relay may.
func (c *Core) AcceptReview(ctx context.Context, caller domain.Caller, in ReviewNote) (domain.Task, error) {
	return c.review(ctx, caller, in, OpReviewAccept)
}

// RequestChanges moves an in_review task back to ready, reason changes_requested (T-19). The note,
// required, is kept as the status note and as a decision comment, so the next claim's bundle
// carries it (S-31 criterion 3, decision W4-07a). The next claim is a new attempt.
func (c *Core) RequestChanges(ctx context.Context, caller domain.Caller, in ReviewNote) (domain.Task, error) {
	return c.review(ctx, caller, in, OpReviewRequestChanges)
}

func (c *Core) review(ctx context.Context, caller domain.Caller, in ReviewNote, op string) (domain.Task, error) {
	var result *domain.Attempt
	accept := op == OpReviewAccept
	var check func(context.Context, uuid.UUID) error
	if accept {
		check = c.childrenClosed // PC-4: a child can be filed while the task waits in review
	}
	return transit(ctx, c, caller, mover[ReviewNote]{
		check: check, graph: accept,
		op: op, in: in, task: in.Task, reason: cmp.Or(in.Reason, in.Note),
		validate: func(in ReviewNote) error { return checkReviewNote(in, op == OpReviewRequestChanges) },
		move: func(ctx context.Context, t *domain.Task) (domain.Move, error) {
			m := domain.Move{Op: op, Note: in.Note}
			if t.Status != domain.StatusInReview {
				return m, nil // the table refuses it before the attempt is read
			}
			var err error
			result, err = c.finishedAttempt(ctx, t)
			if err != nil {
				return m, err
			}
			return m, c.mayReview(ctx, caller, result)
		},
		apply: func(t *domain.Task, _ time.Time) {
			if accept && result != nil {
				t.ResultAttemptID = &result.ID
			}
		},
		after: func(ctx context.Context, t *domain.Task, now time.Time) ([]effect, error) {
			if op != OpReviewRequestChanges {
				return nil, nil
			}
			return c.reviewComment(ctx, caller, t, *in.Note, now)
		},
	})
}

func checkReviewNote(in ReviewNote, required bool) error {
	if err := domain.CheckReason(in.Reason); err != nil {
		return err
	}
	if in.Note == nil {
		if !required {
			return nil
		}
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the review is not valid", Fields: []domain.FieldProblem{
			{Field: argNote, Code: domain.FieldRequired, Problem: "is required: what has to change"},
		}}
	}
	if err := domain.CheckReason(in.Note); err != nil {
		r, _ := domain.RefusalOf(err)
		r.Fields[0].Field = argNote
		return r
	}
	return nil
}

// finishedAttempt is the newest attempt of t that finished done: the work under review.
func (c *Core) finishedAttempt(ctx context.Context, t *domain.Task) (*domain.Attempt, error) {
	all, err := c.ports.Attempts.TaskAttempts(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	for i := len(all) - 1; i >= 0; i-- {
		if o := all[i].Outcome; o != nil && *o == domain.OutcomeDone {
			return &all[i], nil
		}
	}
	return nil, nil //nolint:nilnil // no finished attempt: a task put in review some other way
}

// mayReview is S-31 criterion 4: the owner (admin, or relay on the owner's behalf) reviews any
// work; a Producer may not review the work of an attempt it held or claimed.
func (c *Core) mayReview(ctx context.Context, caller domain.Caller, a *domain.Attempt) error {
	if a == nil || !a.IsActor(caller.ActorID) || caller.OnBehalfOf != "" {
		return nil
	}
	if admin, err := c.may(ctx, caller, domain.CapAdmin); err != nil || admin {
		return err
	}
	return &domain.RefusalError{
		Code: domain.CodeForbidden, Capability: domain.CapAdmin,
		Detail: "the attempt's own holder may not review its work: another producer, or the owner, does (S-31)",
	}
}

// reviewComment is the reviewer's note as a decision comment on the task, after the task's own event.
func (c *Core) reviewComment(ctx context.Context, caller domain.Caller, t *domain.Task, note string, now time.Time) ([]effect, error) {
	var behalf *uuid.UUID
	if caller.OnBehalfOf != "" {
		owner := domain.OwnerActorID()
		behalf = &owner
	}
	cm := domain.NewComment(domain.Comment{
		ID: c.ports.IDs.New(), TaskID: t.ID, Author: caller.ActorID, OnBehalfOf: behalf, CreatedAt: now,
	}, domain.CommentInput{Kind: new(domain.CommentDecision), Body: &note})
	if err := c.ports.Comments.InsertComment(ctx, cm); err != nil {
		return nil, err
	}
	e := &domain.Event{Action: OpCommentAdd, Entity: domain.EntityComment, EntityID: cm.ID, Changes: domain.CommentChanges(cm), Reason: &note}
	return []effect{{event: e, task: t}}, nil
}
