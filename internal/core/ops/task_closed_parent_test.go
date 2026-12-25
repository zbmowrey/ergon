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

// closedFamily files ERG-1, closed as state says over the closed ERG-2, and the open ERG-3.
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
// The refusal names the parent and the way out; a closed task may move there.
func TestNoOpenTaskGoesUnderAClosedParent(t *testing.T) {
	ctx := context.Background()
	for _, state := range []string{"done", "dropped", "deleted"} {
		fail := ""
		h, agent := closing(t, &fail)
		parent := closedFamily(t, h, agent, state)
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
		_, out := update(h, agent, "ERG-2", 2, domain.Input{"parent_id": nil}) // a way out; then back, closed
		_, back := update(h, agent, "ERG-2", 3, move)
		fail = "TaskForUpdate"
		if _, err := reopenTask(h, agent, "ERG-2", false); out != nil || back != nil || !errors.Is(err, errBroken) {
			t.Errorf("a closed task moved out %v and back %v; a store that fails: %v", out, back, err)
		}
	}
}

// graphLock notes the graph lock as the zero id.
type graphLock struct {
	ops.LinkStore
	locked *[]uuid.UUID
}

func (g graphLock) LockGraph(ctx context.Context) error {
	*g.locked = append(*g.locked, uuid.Nil)
	return g.LinkStore.LockGraph(ctx)
}

// 01#7.3: a move, a batch and a drop as a duplicate lock the graph first, then tasks in id order.
func TestParentsAreLockedInIDOrder(t *testing.T) {
	var locked []uuid.UUID
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Links = graphLock{LinkStore: p.Links, locked: &locked}
		p.Tasks = lateChild{Store: store, child: &domain.Task{}, locked: &locked}
	})
	a, b, z := filed(t, h, filer, domain.Input{"title": "a"}), filed(t, h, filer, domain.Input{"title": "b"}), filed(t, h, filer, domain.Input{"title": "z"})
	_, moveErr := update(h, filer, b.Key, b.Version, domain.Input{"parent_id": a.ID})
	moved := locked
	locked = nil
	_, batchErr := h.CreateTaskBatch(context.Background(), filer, ops.TaskBatch{Items: []domain.BatchItem{
		{LocalName: "x", Fields: domain.Input{"title": "x", "parent_id": a.ID}, Links: []domain.BatchLink{{Kind: domain.LinkRelatedTo, To: z.Key}}}, {LocalName: "y", Fields: domain.Input{"title": "y"}, Parent: &b.Key},
	}})
	batch := locked
	locked = nil
	_, dropErr := drop(h, filer, z.Key, domain.ResolutionDuplicate, a.Key)
	if err := errors.Join(moveErr, batchErr, dropErr); err != nil || !slices.Equal(moved[:2], []uuid.UUID{a.ID, b.ID}) || !slices.Equal(batch[:4], []uuid.UUID{uuid.Nil, a.ID, b.ID, z.ID}) || !slices.Equal(locked[:2], []uuid.UUID{uuid.Nil, z.ID}) {
		t.Errorf("%v; a move locked %v, a batch %v, a drop %v", err, moved, batch, locked)
	}
}
