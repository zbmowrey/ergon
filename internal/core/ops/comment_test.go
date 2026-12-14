package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestCommentsGoOnAClosedTaskAndACorrectionRepliesToTheOldOne: P-10 criteria 3 and 4 in the core.
func TestCommentsGoOnAClosedTaskAndACorrectionRepliesToTheOldOne(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	for _, title := range []string{"one", "two"} {
		if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": title}}); err != nil {
			t.Fatal(err)
		}
	}
	closed, err := h.CloseTask(ctx, owner, ops.TaskClose{Task: "ERG-1", Reason: new("done by hand")})
	if err != nil {
		t.Fatal(err)
	}
	first, err := h.AddComment(ctx, owner, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Body: new("It works")}})
	if err != nil || first.Task.Status != closed.Status || first.Task.Version != closed.Version || first.Comment.Kind != domain.CommentNote {
		t.Fatalf("a note on a done task: %+v %v", first, err)
	}
	old := first.Comment.ID.String()
	fix, err := h.AddComment(ctx, owner, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Kind: new("learned"), Body: new("It works on Tuesdays"), ReplyTo: &old}})
	if err != nil || fix.Comment.ReplyTo == nil || *fix.Comment.ReplyTo != first.Comment.ID {
		t.Fatalf("a correction: %+v %v", fix, err)
	}
	if kept, kerr := h.Store.Comment(ctx, first.Comment.ID); kerr != nil || kept != first.Comment {
		t.Errorf("the old note changed: %+v %v", kept, kerr)
	}
	replyElsewhere(t, h, old)
}

// replyElsewhere: a reply to a comment of another task is refused, naming reply_to.
func replyElsewhere(t *testing.T, h harness.Core, old string) {
	t.Helper()
	_, err := h.AddComment(context.Background(), owner, ops.CommentAdd{Task: "ERG-2", Comment: domain.CommentInput{Body: new("x"), ReplyTo: &old}})
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeValidationFailed || r.Fields[0].Field != "reply_to" {
		t.Errorf("a reply to another task's comment: %v", err)
	}
}

// TestACommentForTheOwnerNamesTheOwner: a comment made with relay on_behalf_of the owner keeps
// the owner on the comment and on its event (A-3, 02#8).
func TestACommentForTheOwnerNamesTheOwner(t *testing.T) {
	ctx, h := context.Background(), harness.NewCore(t)
	saved, err := h.SaveActor(ctx, ownerOnUI, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "conductor", DisplayName: "Conductor", Kind: domain.ActorAgent, AgentKind: new("claude-code"),
		Capabilities: []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapRelay},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	relay := domain.Caller{ActorID: saved.Actor.ID, Surface: domain.SurfaceMCP, OnBehalfOf: domain.OwnerHandle}
	got, err := h.AddComment(ctx, relay, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Kind: new("decision"), Body: new("Ship it")}})
	if err != nil || got.Comment.Author != saved.Actor.ID || got.Comment.OnBehalfOf == nil || *got.Comment.OnBehalfOf != domain.OwnerActorID() {
		t.Fatalf("relayed comment: %+v %v", got.Comment, err)
	}
	events, _ := h.Store.Events(ctx, ops.EventQuery{Through: highWater(t, h), Limit: 10})
	last := events[len(events)-1]
	if last.Entity != domain.EntityComment || last.OnBehalfOf == nil || *last.OnBehalfOf != domain.OwnerActorID() {
		t.Errorf("the event: %+v", last)
	}
}
