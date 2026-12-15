package ops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpCommentEdit replaces a comment's body (CM-2, PH-10).
const OpCommentEdit = "comment.edit"

// CommentEdit is what comment.edit takes: the comment, its new body, its version as read (OP-5), a reason.
type CommentEdit struct {
	Comment         string  `json:"comment"`
	Body            *string `json:"body"`
	ExpectedVersion *int64  `json:"expected_version"`
	Reason          *string `json:"reason,omitempty"`
}

// CommentEdited is comment.edit's answer: the comment as stored and the task it is on.
type CommentEdited struct {
	Comment domain.Comment `json:"comment"`
	Task    domain.Task    `json:"task"`
}

// EditComment replaces a comment's body (CM-2): its author only, the owner for one made for the owner.
// The old body stays in the event; the comment's version goes up; the task's does not (CM-4).
func (c *Core) EditComment(ctx context.Context, caller domain.Caller, in CommentEdit) (CommentEdited, error) {
	out, err := write(ctx, c, caller, writeOp[CommentEdit, *CommentEdited]{
		op: OpCommentEdit, in: in, validate: checkCommentEdit, body: c.editComment(caller),
	})
	if err != nil {
		return CommentEdited{}, err
	}
	return *out, nil
}

func checkCommentEdit(in CommentEdit) error {
	if err := domain.CheckCommentEdit(in.Body); err != nil {
		return err
	}
	if err := domain.RequireVersion(in.ExpectedVersion); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

func (c *Core) editComment(caller domain.Caller) func(context.Context, CommentEdit, time.Time) (*CommentEdited, []effect, error) {
	return func(ctx context.Context, in CommentEdit, now time.Time) (*CommentEdited, []effect, error) {
		old, err := c.commentFor(ctx, in.Comment)
		if err != nil {
			return nil, nil, err
		}
		t, err := c.taskForUpdate(ctx, old.TaskID.String()) // serialises edits of the task's comments
		if err != nil {
			return nil, nil, err
		}
		if old, err = c.commentFor(ctx, in.Comment); err == nil { // read again under the lock
			err = checkEditable(caller, old, in)
		}
		if err != nil {
			return nil, nil, err
		}
		if *in.Body == old.Body {
			return &CommentEdited{Comment: old, Task: t}, nil, nil
		}
		cm := domain.EditedComment(old, *in.Body, now)
		if err = c.ports.Comments.UpdateComment(ctx, cm); err != nil {
			return nil, nil, err
		}
		if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil { // keeps last_event_seq with the event (CM-4)
			return nil, nil, err
		}
		e := &domain.Event{
			Action: OpCommentEdit, Entity: domain.EntityComment, EntityID: cm.ID,
			Changes: domain.CommentEditChanges(old, cm), Reason: in.Reason,
		}
		out := &CommentEdited{Comment: cm, Task: t}
		return out, []effect{{event: e, task: &out.Task}}, nil
	}
}

// checkEditable is CM-2's check, then OP-5's.
func checkEditable(caller domain.Caller, old domain.Comment, in CommentEdit) error {
	if !mayEditComment(caller, old) {
		return &domain.RefusalError{
			Code: domain.CodeForbidden, Detail: OpCommentEdit + ": only the author may edit a comment, and one made for the owner only the owner (CM-2)",
		}
	}
	if *in.ExpectedVersion != old.Version {
		return &domain.RefusalError{
			Code: domain.CodeVersionConflict, Version: old.Version, ChangedFields: []string{"body"},
			Detail: "the comment changed since the version the caller read",
		}
	}
	return nil
}

// commentFor reads the comment ref names; a malformed or unknown id is not_found.
func (c *Core) commentFor(ctx context.Context, ref string) (domain.Comment, error) {
	missing := &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityComment, Detail: fmt.Sprintf("no comment %q", ref)}
	id, err := uuid.Parse(ref)
	if err != nil {
		return domain.Comment{}, missing
	}
	cm, err := c.ports.Comments.Comment(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return domain.Comment{}, missing
	}
	return cm, err
}

// mayEditComment is CM-2: the author; for a comment made for the owner, the owner or their relay.
func mayEditComment(caller domain.Caller, cm domain.Comment) bool {
	if cm.OnBehalfOf != nil {
		return caller.ActorID == domain.OwnerActorID() || caller.OnBehalfOf != ""
	}
	return caller.ActorID == cm.Author
}
