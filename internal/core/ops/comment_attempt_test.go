package ops_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestACommentKeepsItsAuthorsOpenAttempt: comment.add records the task's open attempt when the
// author holds it, on the comment and its event, and none for anyone else, on another task or
// after the attempt has ended (02#8).
func TestACommentKeepsItsAuthorsOpenAttempt(t *testing.T) {
	h, attempt := questionCore(t)
	ctx := context.Background()
	commentNames(t, h, askers[0], "ERG-1", attempt)
	commentNames(t, h, askers[1], "ERG-1", "")
	commentNames(t, h, askers[0], "ERG-2", "")
	if _, err := ask(h, askers[0], &attempt, true); err != nil {
		t.Fatal(err)
	}
	commentNames(t, h, askers[0], "ERG-1", attempt)
	if _, err := h.ReleaseAttempt(ctx, askers[0], ops.AttemptRelease{Attempt: attempt, Reason: new("done")}); err != nil {
		t.Fatal(err)
	}
	commentNames(t, h, askers[0], "ERG-1", "")
}

// TestACommentOfTheClaimerNamesTheAttempt: who claimed for another works the attempt as its holder does.
func TestACommentOfTheClaimerNamesTheAttempt(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "t", "goal": "g", "lane": "any"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReadyTask(ctx, owner, ops.TaskReady{Task: "ERG-1"}); err != nil {
		t.Fatal(err)
	}
	got, err := h.ClaimTask(ctx, owner, ops.QueueClaim{Task: new("ERG-1"), Holder: new(harness.Agent(0).Handle)})
	if err != nil {
		t.Fatal(err)
	}
	attempt := got.Attempt.Attempt.ID.String()
	commentNames(t, h, owner, "ERG-1", attempt)
	commentNames(t, h, askers[0], "ERG-1", attempt)
	commentNames(t, h, askers[1], "ERG-1", "")
}

// TestCommentListOfAnAttempt: comment.list reads an ended attempt's comments, and refuses an
// attempt that is no id, that is not there or that is another task's.
func TestCommentListOfAnAttempt(t *testing.T) {
	h, attempt := questionCore(t)
	ctx := context.Background()
	commentNames(t, h, askers[0], "ERG-1", attempt)
	commentNames(t, h, askers[1], "ERG-1", "")
	if _, err := h.ReleaseAttempt(ctx, askers[0], ops.AttemptRelease{Attempt: attempt, Reason: new("done")}); err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]domain.Code{"nope": domain.CodeValidationFailed, uuid.Must(uuid.NewV7()).String(): domain.CodeNotFound} {
		_, err := h.ListComments(ctx, owner, ops.CommentList{Task: "ERG-1", Attempt: ref})
		wantCode(t, "comment.list of attempt "+ref, err, want)
	}
	_, err := h.ListComments(ctx, owner, ops.CommentList{Task: "ERG-2", Attempt: attempt})
	wantCode(t, "comment.list of another task's attempt", err, domain.CodeNotFound)
	page, err := h.ListComments(ctx, owner, ops.CommentList{Task: "ERG-1", Attempt: attempt})
	if err != nil || len(page.Comments) != 1 || page.Comments[0].Author != askers[0].ActorID {
		t.Errorf("comment.list of the ended attempt: %+v %v", page, err)
	}
}

// commentNames adds a comment to task as c and wants the comment and its event to name attempt ("" for none).
func commentNames(t *testing.T, h harness.Core, c domain.Caller, task, attempt string) {
	t.Helper()
	ctx := context.Background()
	got, err := h.AddComment(ctx, c, ops.CommentAdd{Task: task, Comment: domain.CommentInput{Body: new("by " + c.ActorID.String())}})
	if err != nil {
		t.Fatalf("comment.add on %s: %v", task, err)
	}
	history, err := h.TaskHistory(ctx, owner, task, ops.Page{Limit: ops.PageMax})
	if err != nil {
		t.Fatal(err)
	}
	last := history.Events[len(history.Events)-1]
	named := func(id *uuid.UUID) string {
		if id == nil {
			return ""
		}
		return id.String()
	}
	if last.EntityID != got.Comment.ID || named(got.Comment.AttemptID) != attempt || named(last.AttemptID) != attempt {
		t.Errorf("%s by %s: the comment names attempt %q, its event %q, want %q", task, c.ActorID, named(got.Comment.AttemptID), named(last.AttemptID), attempt)
	}
}
