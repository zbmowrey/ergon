package ops

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpCommentAdd adds a note of a kind to a task (P-10).
const OpCommentAdd = "comment.add"

// CommentAdd is what comment.add takes: the task by id or key, the comment and the event's reason.
type CommentAdd struct {
	Task    string              `json:"task"`
	Comment domain.CommentInput `json:"comment"`
	Reason  *string             `json:"reason,omitempty"`
}

// CommentAdded is comment.add's answer: the comment as stored and the task it is on.
type CommentAdded struct {
	Comment domain.Comment `json:"comment"`
	Task    domain.Task    `json:"task"`
}

// AddComment adds a comment to a task, open or closed (CM-1, F-3): after the comments already
// there, with its author and time. A correction replies to the old comment, which stays as it was
// (P-10 criterion 4). The task's fields and version do not change (CM-4); its last_activity_at
// moves. A caller that speaks for the owner (relay, A-3) records the owner as on_behalf_of.
func (c *Core) AddComment(ctx context.Context, caller domain.Caller, in CommentAdd) (CommentAdded, error) {
	out, err := write(ctx, c, caller, writeOp[CommentAdd, *CommentAdded]{
		op: OpCommentAdd, in: in, validate: checkCommentAdd, body: c.addComment(caller),
	})
	if err != nil {
		return CommentAdded{}, err
	}
	return *out, nil
}

func checkCommentAdd(in CommentAdd) error {
	if err := domain.CheckComment(in.Comment); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

func (c *Core) addComment(caller domain.Caller) func(context.Context, CommentAdd, time.Time) (*CommentAdded, []effect, error) {
	return func(ctx context.Context, in CommentAdd, now time.Time) (*CommentAdded, []effect, error) {
		t, err := c.taskForUpdate(ctx, in.Task)
		if denied := c.mayComment(ctx, caller, t, err); denied != nil {
			return nil, nil, denied
		}
		reply, err := c.replyTo(ctx, t.ID, in.Comment.ReplyTo)
		if err != nil {
			return nil, nil, err
		}
		attempt, err := c.authorsAttempt(ctx, caller, t)
		if err != nil {
			return nil, nil, err
		}
		var behalf *uuid.UUID
		if caller.OnBehalfOf != "" { // step 2 let only the owner through (A-3)
			owner := domain.OwnerActorID()
			behalf = &owner
		}
		cm := domain.NewComment(domain.Comment{
			ID: c.ports.IDs.New(), TaskID: t.ID, AttemptID: attempt, Author: caller.ActorID, OnBehalfOf: behalf, ReplyTo: reply, CreatedAt: now,
		}, in.Comment)
		if err = c.ports.Comments.InsertComment(ctx, cm); err != nil {
			return nil, nil, err
		}
		t.LastActivityAt = now // CM-4: the last activity moves, the version stays
		if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
			return nil, nil, err
		}
		e := &domain.Event{
			Action: OpCommentAdd, Entity: domain.EntityComment, EntityID: cm.ID, AttemptID: attempt,
			Changes: domain.CommentChanges(cm), Reason: in.Reason,
		}
		out := &CommentAdded{Comment: cm, Task: t}
		return out, []effect{{event: e, task: &out.Task}}, nil
	}
}

// authorsAttempt is the task's open attempt when the caller holds or claimed it (02#8: the author
// wrote the comment while working that attempt), else nil.
func (c *Core) authorsAttempt(ctx context.Context, caller domain.Caller, t domain.Task) (*uuid.UUID, error) {
	if t.CurrentAttemptID == nil {
		return nil, nil
	}
	a, err := c.ports.Attempts.Attempt(ctx, *t.CurrentAttemptID)
	if err != nil || !a.IsActor(caller.ActorID) {
		return nil, err
	}
	return &a.ID, nil
}

// mayComment is C-08's row rule (criteria 2 and 4): a caller with produce comments on any task
// (CM-1); one let through by consume alone only on a task whose open attempt it holds or claimed.
// Such a caller learns nothing of a task it does not hold, so a missing one is forbidden too.
func (c *Core) mayComment(ctx context.Context, caller domain.Caller, t domain.Task, found error) error {
	produce, err := c.may(ctx, caller, domain.CapProduce)
	switch {
	case err != nil:
		return err
	case produce:
		return found
	case found == nil && t.CurrentAttemptID != nil:
		a, err := c.ports.Attempts.Attempt(ctx, *t.CurrentAttemptID)
		if err != nil || a.IsActor(caller.ActorID) {
			return err
		}
	}
	return &domain.RefusalError{
		Code: domain.CodeForbidden, Capability: domain.CapProduce,
		Detail: OpCommentAdd + " needs the produce capability, or consume on a task you hold (C-08)",
	}
}

// may reports whether caller may use capability c: its actor holds it and its token's scopes, if
// any, name it (step 2's rule, for an operation that decides by the row).
func (c *Core) may(ctx context.Context, caller domain.Caller, cp domain.Capability) (bool, error) {
	me, err := c.ports.Actors.Actor(ctx, caller.ActorID)
	if err != nil {
		return false, err
	}
	return me.Can(cp) && (caller.Scopes == nil || containsCap(caller.Scopes, cp)), nil
}

// replyTo is the id of the comment ref names when it is a comment on task (02#8), nil for none.
func (c *Core) replyTo(ctx context.Context, task uuid.UUID, ref *string) (*uuid.UUID, error) {
	if ref == nil {
		return nil, nil
	}
	id, err := uuid.Parse(*ref)
	if err != nil {
		return nil, domain.ReplyElsewhere()
	}
	old, err := c.ports.Comments.Comment(ctx, id)
	switch {
	case errors.Is(err, ErrNotFound) || (err == nil && old.TaskID != task):
		return nil, domain.ReplyElsewhere()
	case err != nil:
		return nil, err
	}
	return &old.ID, nil
}
