package ops_test

import (
	"context"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestTheBundleHoldsTheTaskAndItsContext: C-06 criterion 1 in the core (W3-04): the parents nearest
// first with their goals, depends_on as dependencies, the other links from either end, every
// comment oldest first with its author's handle, and only the context attachments not removed.
func TestTheBundleHoldsTheTaskAndItsContext(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	agent := domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceMCP}
	k := withContext(t, h, agent)
	got, err := h.ReadBundle(ctx, agent, ops.TaskBundle{Task: k[0]})
	b := got.Bundle
	if err != nil || b.Task.Key != k[0] || got.Budget != ops.BundleBudgetMCP || len(b.Cuts) != 0 {
		t.Fatalf("bundle: %+v %v", got, err)
	}
	if len(b.Comments) != ops.PageMax+1 || b.Comments[0].Author != "agent-0" {
		t.Errorf("%d comments, the first by %q", len(b.Comments), b.Comments[0].Author)
	}
	if len(b.Attachments) != 1 || b.Attachments[0].Attachment.Role != domain.RoleContext {
		t.Errorf("attachments: %+v", b.Attachments)
	}
	checkRelated(t, b, k)
}

// TestTheBundleHoldsTheEarlierAttempts: C-06 criterion 1 (W4-20): a second claim's bundle holds
// the first attempt, ended, with how it ended and who ended it; the open attempt is not among them.
func TestTheBundleHoldsTheEarlierAttempts(t *testing.T) {
	r := newQueueRig(t)
	r.ready("work", "opus", domain.PriorityNormal)
	first := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	if len(first.Bundle.Bundle.EarlierAttempts) != 0 {
		t.Errorf("a first claim's earlier attempts: %+v", first.Bundle.Bundle.EarlierAttempts)
	}
	if _, err := r.h.ReleaseAttempt(r.ctx, r.one, ops.AttemptRelease{Attempt: first.Attempt.Attempt.ID.String(), Reason: new("no free worker")}); err != nil {
		t.Fatal(err)
	}
	got := r.claim(r.two, ops.QueueClaim{Lane: new("opus")}).Bundle.Bundle.EarlierAttempts
	if len(got) != 1 || got[0].Attempt.Number != 1 || *got[0].Attempt.Outcome != domain.OutcomeReleased ||
		*got[0].Attempt.EndNote != "no free worker" || got[0].EndedBy == nil || *got[0].EndedBy != harness.Agent(1).Handle {
		t.Errorf("earlier attempts: %+v", got)
	}
}

// checkRelated: the parents nearest first, the dependency, and the task linking to this one.
func checkRelated(t *testing.T, b domain.Bundle, k []string) {
	t.Helper()
	switch {
	case len(b.Parents) != 2 || b.Parents[0].Key != k[1] || b.Parents[1].Key != k[2]:
		t.Errorf("parents, nearest first: %+v", b.Parents)
	case len(b.Dependencies) != 1 || b.Dependencies[0].Key != k[3] || b.Dependencies[0].Status != domain.StatusInbox:
		t.Errorf("dependencies: %+v", b.Dependencies)
	case len(b.Links) != 1 || !b.Links[0].Inbound || b.Links[0].Other.Key != k[4] || b.Links[0].Kind != domain.LinkFollowUpOf:
		t.Errorf("other links: %+v", b.Links)
	}
}

// withContext files five tasks, the first with two parents (the second and third), a dependency
// (the fourth), a task linking to it (the fifth), two pages of comments and two attachments, one of
// role context; it returns their keys.
func withContext(t *testing.T, h harness.Core, agent domain.Caller) []string {
	t.Helper()
	ctx := context.Background()
	k := file(t, h, agent, 5)
	parent(t, h, k[0], k[1])
	parent(t, h, k[1], k[2])
	for _, l := range [][3]string{{k[0], k[3], domain.LinkDependsOn}, {k[4], k[0], domain.LinkFollowUpOf}} {
		if _, err := link(h, agent, l[0], l[1], l[2]); err != nil {
			t.Fatal(err)
		}
	}
	for range ops.PageMax + 1 { // two pages of comments
		if _, err := h.AddComment(ctx, agent, ops.CommentAdd{Task: k[0], Comment: domain.CommentInput{Body: new("noted")}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{domain.RoleContext, domain.RoleOther} {
		in := domain.AttachmentInput{Kind: domain.AttachmentLink, Role: new(role), URL: new("https://example.com/" + role)}
		if _, err := h.AddAttachment(ctx, agent, ops.AttachmentAdd{Task: k[0], Attachment: in}); err != nil {
			t.Fatal(err)
		}
	}
	return k
}

// parent makes parent the parent of child in the store (task.create's parent comes with W3-08).
func parent(t *testing.T, h harness.Core, child, parent string) {
	t.Helper()
	ctx := context.Background()
	c, err := h.GetTask(ctx, ownerCaller, child)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.GetTask(ctx, ownerCaller, parent)
	if err != nil {
		t.Fatal(err)
	}
	c.ParentID = &p.ID
	if err := h.Store.UpdateTask(ctx, c); err != nil {
		t.Fatal(err)
	}
}

// TestTheBundleBudgetIsTheSurfaces: max_bytes defaults per surface and is refused out of range
// (API-13, MCP-10), before the task is read; an unknown task is not_found (C-06 criterion 3).
func TestTheBundleBudgetIsTheSurfaces(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	k := file(t, h, ownerCaller, 1)
	for _, c := range []struct {
		surface domain.Surface
		asked   int
		want    int
	}{
		{domain.SurfaceAPI, 0, ops.BundleBudgetAPI},
		{domain.SurfaceAPI, ops.BundleBudgetAPIMax, ops.BundleBudgetAPIMax},
		{domain.SurfaceAPI, ops.BundleBudgetAPIMax + 1, 0},
		{domain.SurfaceMCP, 0, ops.BundleBudgetMCP},
		{domain.SurfaceMCP, ops.BundleBudgetMin, ops.BundleBudgetMin},
		{domain.SurfaceMCP, ops.BundleBudgetMCPMax + 1, 0},
		{domain.SurfaceMCP, ops.BundleBudgetMin - 1, 0},
		{domain.SurfaceAPI, -1, 0},
	} {
		caller := ownerCaller
		caller.Surface = c.surface
		got, err := h.ReadBundle(ctx, caller, ops.TaskBundle{Task: k[0], MaxBytes: c.asked})
		r, refused := domain.RefusalOf(err)
		switch {
		case c.want == 0 && (!refused || r.Code != domain.CodeValidationFailed || r.Fields[0].Field != "max_bytes"):
			t.Errorf("%s %d: %v, want max_bytes refused", c.surface, c.asked, err)
		case c.want != 0 && (err != nil || got.Budget != c.want):
			t.Errorf("%s %d: budget %d %v, want %d", c.surface, c.asked, got.Budget, err, c.want)
		}
	}
	if _, err := h.ReadBundle(ctx, ownerCaller, ops.TaskBundle{Task: "ERG-404"}); !isCode(err, domain.CodeNotFound) {
		t.Errorf("an unknown task: %v", err)
	}
}

// TestTheBundleNamesTheTaskOperationsTheCallerMayCall: available_operations (decision ERG-2348) are
// the operations on one task the caller's capabilities allow: a read token reads, a producer writes.
func TestTheBundleNamesTheTaskOperationsTheCallerMayCall(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	k := file(t, h, ownerCaller, 1)
	reader := domain.Caller{ActorID: harness.Agent(0).ID, Scopes: []domain.Capability{domain.CapRead}}
	producer := domain.Caller{ActorID: harness.Agent(0).ID}
	read, err := h.ReadBundle(ctx, reader, ops.TaskBundle{Task: k[0]})
	if err != nil {
		t.Fatal(err)
	}
	wrote, err := h.ReadBundle(ctx, producer, ops.TaskBundle{Task: k[0]})
	if err != nil {
		t.Fatal(err)
	}
	r, w := read.Bundle.Operations, wrote.Bundle.Operations
	if !slices.Contains(r, ops.OpTaskBundle) || slices.Contains(r, ops.OpTaskUpdate) || slices.Contains(r, ops.OpTaskList) {
		t.Errorf("a reader's operations: %v", r)
	}
	if !slices.Contains(w, ops.OpTaskUpdate) || !slices.Contains(w, ops.OpCommentAdd) || slices.Contains(w, ops.OpTaskCreate) {
		t.Errorf("a producer's operations: %v", w)
	}
}
