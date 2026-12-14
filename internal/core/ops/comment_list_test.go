package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestCommentListPagesOldestFirstByKind: comment.list reads a task's comments in the order they
// were added, a page at a time, of the kinds asked for; a cursor of another task is refused.
func TestCommentListPagesOldestFirstByKind(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	for _, title := range []string{"one", "two"} {
		if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": title}}); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for _, k := range []string{"note", "tried", "note"} {
		got, err := h.AddComment(ctx, owner, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Kind: new(k), Body: new(k)}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.Comment.ID.String())
	}
	first, err := h.ListComments(ctx, owner, ops.CommentList{Task: "ERG-1", Limit: 2})
	if err != nil || len(first.Comments) != 2 || !first.More || first.Comments[0].ID.String() != ids[0] {
		t.Fatalf("first page: %+v %v", first, err)
	}
	rest, err := h.ListComments(ctx, owner, ops.CommentList{Task: "ERG-1", Cursor: ids[1]})
	if err != nil || len(rest.Comments) != 1 || rest.More || rest.Comments[0].ID.String() != ids[2] {
		t.Fatalf("second page: %+v %v", rest, err)
	}
	notes, err := h.ListComments(ctx, owner, ops.CommentList{Task: "ERG-1", Kinds: []string{"note"}})
	if err != nil || len(notes.Comments) != 2 {
		t.Errorf("notes: %+v %v", notes, err)
	}
	listRefusals(t, h, ids[0])
}

// listRefusals: a cursor of another task or that is no id, and a kind that is not one, are refused.
func listRefusals(t *testing.T, h harness.Core, first string) {
	t.Helper()
	ctx := context.Background()
	for what, in := range map[string]ops.CommentList{
		"a cursor of another task": {Task: "ERG-2", Cursor: first},
		"a cursor that is no id":   {Task: "ERG-1", Cursor: "x"},
		"a kind that is not one":   {Task: "ERG-1", Kinds: []string{"question"}},
	} {
		if _, err := h.ListComments(ctx, owner, in); err == nil {
			t.Errorf("%s was read", what)
		}
	}
}
