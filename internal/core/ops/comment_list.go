package ops

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpCommentList reads a page of one task's comments, oldest first (04#7, P-10).
const OpCommentList = "comment.list"

// CommentList is what comment.list takes: the task by id or key, the kinds to keep (all when
// none), the cursor (the id of the last comment of the page before) and how many (0: PageDefault).
type CommentList struct {
	Task   string
	Kinds  []string
	Cursor string
	Limit  int
}

// CommentPage is a page of comments, oldest first; More says that later ones were left out: ask
// again with the last one's id as the cursor.
type CommentPage struct {
	Comments []domain.Comment
	More     bool
}

// ListComments reads a page of a task's comments, oldest first, of the kinds asked for (P-10
// criterion 1: a new comment comes after those already there).
func (c *Core) ListComments(ctx context.Context, caller domain.Caller, in CommentList) (CommentPage, error) {
	return read(ctx, c, caller, OpCommentList, func(ctx context.Context) (CommentPage, error) {
		limit, err := Page{Limit: in.Limit}.check()
		if err == nil {
			err = checkKinds(in.Kinds)
		}
		if err != nil {
			return CommentPage{}, err
		}
		t, err := c.task(ctx, in.Task)
		if err != nil {
			return CommentPage{}, err
		}
		after, err := c.commentCursor(ctx, t.ID, in.Cursor)
		if err != nil {
			return CommentPage{}, err
		}
		rows, err := c.ports.Comments.TaskComments(ctx, CommentQuery{Task: t.ID, Kinds: in.Kinds, After: after, Limit: limit + 1})
		if err != nil {
			return CommentPage{}, err
		}
		return CommentPage{Comments: rows[:min(len(rows), limit)], More: len(rows) > limit}, nil
	})
}

func checkKinds(kinds []string) error {
	for _, k := range kinds {
		if !domain.CommentKindValid(k) {
			return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the filter is not valid", Fields: []domain.FieldProblem{{
				Field: "kind", Code: domain.FieldNotAllowed, Problem: "must be one of note, decision, tried, failed, worked, learned or next",
			}}}
		}
	}
	return nil
}

// commentCursor is the comment a page continues after: cursor is its id, and it must be on task.
func (c *Core) commentCursor(ctx context.Context, task uuid.UUID, cursor string) (*domain.Comment, error) {
	if cursor == "" {
		return nil, nil
	}
	bad := &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the page is not valid", Fields: []domain.FieldProblem{{
		Field: "cursor", Code: domain.FieldMalformed, Problem: "must be the next_cursor of a page of this task's comments",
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
