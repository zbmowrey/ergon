package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func batchOf(items ...domain.BatchItem) ops.TaskBatch { return ops.TaskBatch{Items: items} }

func titled(name string) domain.BatchItem {
	return domain.BatchItem{LocalName: name, Fields: domain.Input{"title": name}}
}

// refusal is what a refused batch must answer: its code and the field named first.
type refusal struct {
	code  domain.Code
	field string
}

// refusedAt checks a batch refusal names its field, and that nothing was filed.
func refusedAt(t *testing.T, h harness.Core, before int, err error, want refusal) {
	t.Helper()
	r, ok := domain.RefusalOf(err)
	if !ok || r.Code != want.code || len(r.Fields) == 0 || r.Fields[0].Field != want.field {
		t.Errorf("want %s naming %s, got %v", want.code, want.field, err)
	}
	if n, _ := h.Store.CountTasks(context.Background()); n != before {
		t.Errorf("a refused batch filed %d tasks", n-before)
	}
}

// TestABatchLinksToOlderTasksAndNamesTheItemOfARefusal: P-05 in the core, beyond the model: a parent
// and links naming tasks filed before, a related_to whose from end is the older task, and refusals
// from filing (an unknown task, a lane that is not there, a link made twice), each naming its item.
func TestABatchLinksToOlderTasksAndNamesTheItemOfARefusal(t *testing.T) {
	h, ctx := harness.NewCore(t), context.Background()
	older, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "older"}})
	if err != nil {
		t.Fatal(err)
	}
	child := titled("child")
	child.Parent = &older.Key
	child.Links = []domain.BatchLink{{Kind: domain.LinkRelatedTo, To: older.Key}, {Kind: domain.LinkDependsOn, To: older.ID.String()}}
	got, err := h.CreateTaskBatch(ctx, owner, batchOf(child))
	if err != nil || got[0].Task.ParentID == nil || *got[0].Task.ParentID != older.ID {
		t.Fatalf("a batch under an older task: %+v %v", got, err)
	}
	if links, _ := h.Store.TaskLinks(ctx, older.ID); len(links) != 2 {
		t.Errorf("the older task has %d links; want 2", len(links))
	}
	before, _ := h.Store.CountTasks(ctx)
	unknown := titled("a")
	unknown.Parent = new("ERG-404")
	_, err = h.CreateTaskBatch(ctx, owner, batchOf(titled("first"), unknown))
	refusedAt(t, h, before, err, refusal{domain.CodeNotFound, "items/1/parent"})
	laneless := titled("b")
	laneless.Fields["lane"] = "nowhere"
	_, err = h.CreateTaskBatch(ctx, owner, batchOf(titled("first"), laneless))
	refusedAt(t, h, before, err, refusal{domain.CodeValidationFailed, "items/1/lane"})
	twice := titled("c")
	twice.Links = []domain.BatchLink{{Kind: domain.LinkDependsOn, To: older.Key}, {Kind: domain.LinkDependsOn, To: older.Key}}
	_, err = h.CreateTaskBatch(ctx, owner, batchOf(twice))
	refusedAt(t, h, before, err, refusal{domain.CodeDuplicate, "items/0/links/1/to"})
	gone := titled("d")
	gone.Links = []domain.BatchLink{{Kind: domain.LinkDependsOn, To: "ERG-404"}}
	_, err = h.CreateTaskBatch(ctx, owner, batchOf(gone))
	refusedAt(t, h, before, err, refusal{domain.CodeNotFound, "items/0/links/0/to"})
	related := titled("e")
	related.Links = []domain.BatchLink{{Kind: domain.LinkRelatedTo, To: older.Key}}
	if _, err := h.CreateTaskBatch(ctx, owner, batchOf(related)); err != nil {
		t.Errorf("a second related_to to the older task: %v", err)
	}
}

// TestABatchSentAgainWithItsKeyIsReplayed: P-05 criterion 3 in the core.
func TestABatchSentAgainWithItsKeyIsReplayed(t *testing.T) {
	h, ctx := harness.NewCore(t), context.Background()
	c := owner
	c.IdempotencyKey = "batch-1"
	first, err := h.CreateTaskBatch(ctx, c, batchOf(titled("a"), titled("b")))
	if err != nil {
		t.Fatal(err)
	}
	again, err := h.CreateTaskBatch(ctx, c, batchOf(titled("a"), titled("b")))
	if err != nil || len(again) != 2 || again[1].Task.ID != first[1].Task.ID {
		t.Errorf("the replay: %+v %v", again, err)
	}
	if n, _ := h.Store.CountTasks(ctx); n != 2 {
		t.Errorf("%d tasks after the replay; want 2", n)
	}
}
