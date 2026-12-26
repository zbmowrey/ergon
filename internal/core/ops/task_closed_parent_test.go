package ops_test

import (
	"context"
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
		h, agent := harness.NewCore(t), filer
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
		if out != nil || back != nil {
			t.Errorf("a closed task moved out %v and back %v", out, back)
		}
	}
}

// PC-3 is about a new child: a parent whose attempt was revived over its child does not refuse the
// child's reopen.
func TestAReopenUnderAHeldParentIsAllowed(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	parent := filed(t, h, agent, domain.Input{"title": "parent"})
	kid := filed(t, h, agent, domain.Input{"title": "kid", "parent_id": parent.ID})
	_, closeErr := closeTask(h, agent, kid.Key)
	fail = "Held"
	if _, err := reopenTask(h, agent, kid.Key, false); closeErr != nil || err != nil {
		t.Errorf("close %v; reopen under a held parent %v", closeErr, err)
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

// 01#7.3, PC-7: each write that brings a task under a parent, and each close and drop, takes the
// graph lock before any row, so none of them waits for it while it holds one.
func TestTheGraphLockComesFirst(t *testing.T) {
	var locked []uuid.UUID
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Links = graphLock{LinkStore: p.Links, locked: &locked}
		p.Tasks = lateChild{Store: store, child: &domain.Task{}, locked: &locked}
	})
	a, b := filed(t, h, filer, domain.Input{"title": "a"}), filed(t, h, filer, domain.Input{"title": "b"})
	under := domain.Input{"title": "c", "parent_id": a.ID}
	for i, op := range []func() error{
		func() error { _, err := child(h, a, domain.Input{"title": "c"}); return err },
		func() error {
			_, err := h.CreateTaskBatch(context.Background(), filer, ops.TaskBatch{Items: []domain.BatchItem{{LocalName: "x", Fields: under, Links: []domain.BatchLink{{Kind: domain.LinkRelatedTo, To: b.Key}}}}})
			return err
		},
		func() error { _, err := update(h, filer, b.Key, b.Version, under); return err },
		func() error {
			_, err := update(h, filer, b.Key, b.Version+1, domain.Input{"parent_id": nil})
			return err
		},
		func() error { _, err := closeTask(h, filer, b.Key); return err },
		func() error { _, err := reopenTask(h, filer, b.Key, false); return err },
		func() error { _, err := drop(h, filer, b.Key, domain.ResolutionDuplicate, a.Key); return err },
		func() error {
			_, err := h.ClaimTask(context.Background(), filer, ops.QueueClaim{Task: &a.Key})
			if codeOf(err) == domain.CodeNotEligible { // it has children
				return nil
			}
			return err
		},
	} {
		locked = nil
		if err := op(); err != nil || len(locked) == 0 || locked[0] != uuid.Nil || slices.Contains(locked[1:], uuid.Nil) {
			t.Errorf("write %d: %v; it locked %v, want the graph once and first", i, err, locked)
		}
	}
}
