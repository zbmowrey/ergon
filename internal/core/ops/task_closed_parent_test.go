package ops_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// closedFamily files ERG-1 over the closed ERG-2 and closes it as state says; ERG-3 is open and has
// no parent.
func closedFamily(t *testing.T, h harness.Core, c domain.Caller, state string) domain.Task {
	t.Helper()
	parent := filed(t, h, c, domain.Input{"title": "parent"})
	filed(t, h, c, domain.Input{"title": "kid", "parent_id": parent.ID})
	filed(t, h, c, domain.Input{"title": "loose"})
	_, err := closeTask(h, c, "ERG-2")
	if err == nil && state == "dropped" {
		_, err = cascade(h, c, "ERG-1")
	} else if err == nil {
		_, err = closeTask(h, c, "ERG-1")
	}
	if err == nil && state == "deleted" {
		_, err = h.DeleteTask(context.Background(), ownerOnUI, ops.TaskDeletion{Task: "ERG-1", Reason: new("filed twice")})
	}
	if err != nil {
		t.Fatal(err)
	}
	return parent
}

// PC-7: no open task is filed, moved or reopened under a done, dropped or deleted parent.
// The refusal names the parent and the way out, and writes nothing; a closed task may move there.
func TestNoOpenTaskGoesUnderAClosedParent(t *testing.T) {
	ctx := context.Background()
	for _, state := range []string{"done", "dropped", "deleted"} {
		fail := ""
		h, agent := closing(t, &fail)
		parent := closedFamily(t, h, agent, state)
		before, _ := h.Store.HighWaterSeq(ctx)
		move := domain.Input{"parent_id": parent.ID}
		_, file := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "late", "parent_id": parent.ID}})
		_, batch := h.CreateTaskBatch(ctx, agent, ops.TaskBatch{Items: []domain.BatchItem{{LocalName: "a", Fields: domain.Input{"title": "a"}, Parent: &parent.Key}}})
		_, moved := update(h, agent, "ERG-3", 1, move)
		_, reopen := reopenTask(h, agent, "ERG-2", true)
		for what, err := range map[string]error{"file": file, "batch": batch, "move": moved, "reopen": reopen} {
			if !strings.HasSuffix(fieldOf(err), "parent_id not_allowed") || !strings.Contains(err.Error(), "ERG-1 is "+state) || !strings.Contains(err.Error(), "reopen ERG-1 first") {
				t.Errorf("%s under a %s parent: %v", what, state, err)
			}
		}
		if after, _ := h.Store.HighWaterSeq(ctx); after != before {
			t.Errorf("%s: the refusals wrote %d events", state, after-before)
		}
		_, out := update(h, agent, "ERG-2", 2, domain.Input{"parent_id": nil}) // a way out; then back, closed
		_, back := update(h, agent, "ERG-2", 3, move)
		fail = "TaskForUpdate"
		if _, err := reopenTask(h, agent, "ERG-2", false); out != nil || back != nil || !errors.Is(err, errBroken) {
			t.Errorf("a closed task moved out %v and back %v; a store that fails: %v", out, back, err)
		}
	}
}

// 01#7.3: a move locks the task and its new parent, and a batch the tasks it names, in id order.
func TestParentsAreLockedInIDOrder(t *testing.T) {
	var locked []uuid.UUID
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Tasks = lateChild{Store: store, child: &domain.Task{}, locked: &locked}
	})
	low, high := filed(t, h, filer, domain.Input{"title": "low"}), filed(t, h, filer, domain.Input{"title": "high"})
	last := filed(t, h, filer, domain.Input{"title": "last"})
	_, err := update(h, filer, high.Key, high.Version, domain.Input{"parent_id": low.ID})
	moved := locked
	locked = nil
	_, batchErr := h.CreateTaskBatch(context.Background(), filer, ops.TaskBatch{Items: []domain.BatchItem{
		{LocalName: "a", Fields: domain.Input{"title": "a"}, Parent: &last.Key, Links: []domain.BatchLink{{Kind: domain.LinkRelatedTo, To: high.Key}}}, {LocalName: "b", Fields: domain.Input{"title": "b", "parent_id": low.ID}},
	}})
	want := []uuid.UUID{low.ID, high.ID}
	if err != nil || batchErr != nil || !slices.Equal(moved[:2], want) || !slices.Equal(locked[:3], append(want, last.ID)) {
		t.Errorf("a move locked %v (%v), a batch %v (%v); want %v first", moved, err, locked, batchErr, want)
	}
}
