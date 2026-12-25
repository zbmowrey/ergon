package ops

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpCommentList reads a page of one task's comments, oldest first unless asked for newest (04#7, P-10).
const OpCommentList = "comment.list"

// The orders of comment.list: by the time added, the id breaking a tie.
const (
	CommentOrderOldest = "oldest"
	CommentOrderNewest = "newest"
)

// CommentList is what comment.list takes: the task by id or key, the kinds to keep (all when
// none), After (only comments added later than it), the order (CommentOrderOldest when empty), the
// cursor (the id of the last comment of the page before) and how many (0: PageDefault).
type CommentList struct {
	Task   string
	Kinds  []string
	After  *time.Time
	Order  string
	Cursor string
	Limit  int

	// Attempt keeps only the comments written while working it.
	Attempt string
}

// CommentPage is a page of comments in the order asked for; More says that some were left out: ask
// again with the last one's id as the cursor and the same filters and order.
type CommentPage struct {
	Comments []domain.Comment
	More     bool
}

// ListComments reads a page of a task's comments, of the kinds and after the time asked for, oldest
// first by default (P-10 criterion 1: a new comment comes after those already there).
func (c *Core) ListComments(ctx context.Context, caller domain.Caller, in CommentList) (CommentPage, error) {
	return read(ctx, c, caller, OpCommentList, func(ctx context.Context) (CommentPage, error) {
		limit, err := Page{Limit: in.Limit}.check()
		if err == nil {
			err = checkKinds(in.Kinds)
		}
		if err == nil {
			err = checkCommentOrder(in.Order)
		}
		if err != nil {
			return CommentPage{}, err
		}
		t, err := c.task(ctx, in.Task)
		if err != nil {
			return CommentPage{}, err
		}
		attempt, err := c.taskAttempt(ctx, t.ID, in.Attempt)
		if err != nil {
			return CommentPage{}, err
		}
		cursor, err := c.commentCursor(ctx, t.ID, in.Cursor)
		if err != nil {
			return CommentPage{}, err
		}
		rows, err := c.ports.Comments.TaskComments(ctx, CommentQuery{
			Task: t.ID, Kinds: in.Kinds, Attempt: attempt, Since: in.After, Newest: in.Order == CommentOrderNewest, After: cursor, Limit: limit + 1,
		})
		if err != nil {
			return CommentPage{}, err
		}
		return CommentPage{Comments: rows[:min(len(rows), limit)], More: len(rows) > limit}, nil
	})
}

func checkKinds(kinds []string) error {
	for _, k := range kinds {
		if !domain.CommentKindValid(k) {
			return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: filterNotValid, Fields: []domain.FieldProblem{{
				Field: "kind", Code: domain.FieldNotAllowed, Problem: "must be one of note, decision, tried, failed, worked, learned or next",
			}}}
		}
	}
	return nil
}

// taskAttempt is the id of the attempt ref names when it is one of task's, nil for none. One that
// is not there, or is another task's, is not found.
func (c *Core) taskAttempt(ctx context.Context, task uuid.UUID, ref string) (*uuid.UUID, error) {
	if ref == "" {
		return nil, nil
	}
	id, err := attemptID(ref, filterNotValid)
	if err != nil {
		return nil, err
	}
	a, err := c.ports.Attempts.Attempt(ctx, id)
	if err == nil && a.TaskID != task {
		err = ErrNotFound
	}
	if err != nil {
		return nil, notFoundAttempt(err, ref+" of this task")
	}
	return &id, nil
}

func checkCommentOrder(order string) error {
	switch order {
	case "", CommentOrderOldest, CommentOrderNewest:
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: filterNotValid, Fields: []domain.FieldProblem{{
		Field: "order", Code: domain.FieldNotAllowed, Problem: "must be " + CommentOrderOldest + " or " + CommentOrderNewest,
	}}}
}

// commentCursor is the comment a page continues after: cursor is its id, and it must be on task.
func (c *Core) commentCursor(ctx context.Context, task uuid.UUID, cursor string) (*domain.Comment, error) {
	if cursor == "" {
		return nil, nil
	}
	bad := &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: pageNotValid, Fields: []domain.FieldProblem{{
		Field: fieldCursor, Code: domain.FieldMalformed, Problem: "must be the next_cursor of a page of this task's comments",
	}}}
	id, err := uuid.Parse(cursor)
	if err != nil {
		return nil, bad
	}
	cm, err := c.ports.Comments.Comment(ctx, id)
	switch {
	case errors.Is(err, ErrNotFound) || (err == nil && cm.TaskID != task):
		return nil, bad
	case err != nil:
		return nil, err
	}
	return &cm, nil
}
