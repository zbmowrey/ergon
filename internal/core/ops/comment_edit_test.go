package ops_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestEditingACommentKeepsTheOldTextInTheHistory: O-14 criterion 5, CM-2 and CM-3 in the core. The
// author's edit sets the new body, edited_at and the comment's version, leaves the task's version,
// and writes one event with the body before and after; the same words change nothing; a stale
// version and another author are refused, writing nothing.
func TestEditingACommentKeepsTheOldTextInTheHistory(t *testing.T) {
	ctx, h := context.Background(), harness.NewCore(t)
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	added, err := h.AddComment(ctx, owner, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Body: new("First words")}})
	if err != nil {
		t.Fatal(err)
	}
	id := added.Comment.ID.String()
	got, err := h.EditComment(ctx, owner, ops.CommentEdit{Comment: id, Body: new("Better words"), ExpectedVersion: new(int64(1)), Reason: new("typo")})
	if err != nil || got.Comment.Body != "Better words" || got.Comment.Version != 2 || got.Comment.EditedAt == nil || got.Task.Version != added.Task.Version {
		t.Fatalf("an edit: %+v %v", got, err)
	}
	if kept, kerr := h.Store.Comment(ctx, added.Comment.ID); kerr != nil || kept != got.Comment {
		t.Errorf("stored: %+v %v", kept, kerr)
	}
	checkEditEvent(t, h, added.Comment.ID)
	same(t, h, id)
	refusals(t, h, id)
}

// same: the same words change nothing.
func same(t *testing.T, h harness.Core, id string) {
	t.Helper()
	ctx := context.Background()
	before := highWater(t, h)
	got, err := h.EditComment(ctx, owner, ops.CommentEdit{Comment: id, Body: new("Better words"), ExpectedVersion: new(int64(2))})
	if err != nil || got.Comment.Version != 2 || highWater(t, h) != before {
		t.Errorf("the same words: %+v %v", got, err)
	}
}

// refusals: a stale version, no version, a blank body, no comment and another author are refused,
// writing nothing.
func refusals(t *testing.T, h harness.Core, id string) {
	t.Helper()
	refuse := refusing(t, h)
	refuse("a stale version", owner, ops.CommentEdit{Comment: id, Body: new("x"), ExpectedVersion: new(int64(1))}, domain.CodeVersionConflict)
	refuse("no version", owner, ops.CommentEdit{Comment: id, Body: new("x")}, domain.CodeValidationFailed)
	refuse("a blank body", owner, ops.CommentEdit{Comment: id, Body: new(" "), ExpectedVersion: new(int64(2))}, domain.CodeValidationFailed)
	refuse("no such comment", owner, ops.CommentEdit{Comment: "nope", Body: new("x"), ExpectedVersion: new(int64(1))}, domain.CodeNotFound)
	other := otherAuthor(t, h)
	before := highWater(t, h)
	refuse("another author", other, ops.CommentEdit{Comment: id, Body: new("x"), ExpectedVersion: new(int64(2))}, domain.CodeForbidden)
	if highWater(t, h) != before {
		t.Error("a refused edit wrote an event")
	}
}

// refusing is a check that an edit by caller of in is refused with code.
func refusing(t *testing.T, h harness.Core) func(string, domain.Caller, ops.CommentEdit, domain.Code) {
	return func(what string, caller domain.Caller, in ops.CommentEdit, code domain.Code) {
		t.Helper()
		_, err := h.EditComment(context.Background(), caller, in)
		if r, ok := domain.RefusalOf(err); !ok || r.Code != code {
			t.Errorf("%s: %v, want %s", what, err, code)
		}
	}
}

// otherAuthor is a caller who may produce, and is not the owner.
func otherAuthor(t *testing.T, h harness.Core) domain.Caller {
	t.Helper()
	ctx := context.Background()
	if _, err := h.SaveActor(ctx, ownerOnUI, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "other", DisplayName: "Other", Kind: domain.ActorAgent, AgentKind: new("claude-code"),
		Capabilities: []domain.Capability{domain.CapRead, domain.CapProduce},
	}}); err != nil {
		t.Fatal(err)
	}
	a, err := h.Store.ActorByHandle(ctx, "other")
	if err != nil {
		t.Fatal(err)
	}
	return domain.Caller{ActorID: a.ID, Surface: domain.SurfaceAPI}
}

// checkEditEvent: the edit wrote one event with the body before and after (CM-3).
func checkEditEvent(t *testing.T, h harness.Core, id uuid.UUID) {
	t.Helper()
	events, _ := h.Store.Events(context.Background(), ops.EventQuery{Through: highWater(t, h), Limit: 10})
	last := events[len(events)-1]
	if last.Action != ops.OpCommentEdit || last.Entity != domain.EntityComment || last.EntityID != id || len(last.Changes) != 1 ||
		string(last.Changes[0].Before) != `"First words"` || string(last.Changes[0].After) != `"Better words"` {
		t.Errorf("the event: %+v", last)
	}
}
