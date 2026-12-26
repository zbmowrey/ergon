package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func child(h harness.Core, parent domain.Task, fields domain.Input) (domain.Task, error) {
	fields["parent_id"] = parent.ID
	return h.CreateTask(context.Background(), filer, ops.TaskInput{Fields: fields})
}

func fieldOf(err error) string {
	if r, ok := domain.RefusalOf(err); ok && len(r.Fields) > 0 {
		return r.Fields[0].Field + " " + string(r.Fields[0].Code)
	}
	return ""
}

func TestSplitAParentThatIsNotThereIsRefused(t *testing.T) {
	h := harness.NewCore(t)
	gone := domain.Task{ID: harness.Agent(1).ID}
	if _, err := child(h, gone, domain.Input{"title": "c"}); fieldOf(err) != "parent_id no_such_row" {
		t.Errorf("a parent that is not there: %v", err)
	}
}

// PC-1: no task its own ancestor, and at most ParentDepthMax parents above any task.
func TestSplitRefusesACycleAndAChainTooDeep(t *testing.T) {
	h := harness.NewCore(t)
	chain := []domain.Task{filed(t, h, filer, domain.Input{"title": "top"})}
	for range domain.ParentDepthMax {
		next, err := child(h, chain[len(chain)-1], domain.Input{"title": "level"})
		if err != nil {
			t.Fatal(err)
		}
		chain = append(chain, next)
	}
	if _, err := child(h, chain[len(chain)-1], domain.Input{"title": "too deep"}); fieldOf(err) != "parent_id out_of_range" {
		t.Errorf("a sixth parent: %v", err)
	}
	top := chain[0]
	for _, under := range []domain.Task{top, chain[2]} {
		if _, err := update(h, filer, top.Key, top.Version, domain.Input{"parent_id": under.ID}); codeOf(err) != domain.CodeCycle {
			t.Errorf("top under %s: %v", under.Key, err)
		}
	}
	// Moving the chain's second task (four levels below it) under a new task's child goes too deep.
	other := filed(t, h, filer, domain.Input{"title": "other"})
	otherChild, err := child(h, other, domain.Input{"title": "other child"})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := h.GetTask(context.Background(), filer, chain[1].Key)
	if _, err = update(h, filer, second.Key, second.Version, domain.Input{"parent_id": otherChild.ID}); fieldOf(err) != "parent_id out_of_range" {
		t.Errorf("a subtree moved too deep: %v", err)
	}
	if _, err = update(h, filer, second.Key, second.Version, domain.Input{"parent_id": other.ID}); err != nil {
		t.Errorf("a subtree moved as deep as before: %v", err)
	}
}

// A change of external_ref takes the task's full row lock first (01#7.3); when it cannot, nothing changes.
func TestAnExternalRefChangeLocksTheKey(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := filed(t, h, agent, domain.Input{"title": "task"})
	fail = "LockTaskKey"
	if _, err := update(h, agent, task.Key, task.Version, domain.Input{"external_ref": "r"}); !errors.Is(err, errBroken) {
		t.Errorf("a change of external_ref: %v", err)
	}
	if _, err := update(h, agent, task.Key, task.Version, domain.Input{"title": "other"}); err != nil {
		t.Errorf("a change of the title: %v", err)
	}
}

// A batch that cannot lock a task it names files nothing (01#7.3).
func TestABatchLocksTheTasksItNames(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	older := filed(t, h, agent, domain.Input{"title": "older"})
	for _, it := range []domain.BatchItem{
		{LocalName: "x", Fields: domain.Input{"title": "x"}, Parent: &older.Key},
		{LocalName: "x", Fields: domain.Input{"title": "x", "parent_id": older.ID}},
		{LocalName: "x", Fields: domain.Input{"title": "x"}, Links: []domain.BatchLink{{Kind: domain.LinkRelatedTo, To: older.Key}}},
	} {
		fail = "TaskForUpdate"
		if _, err := h.CreateTaskBatch(context.Background(), agent, ops.TaskBatch{Items: []domain.BatchItem{it}}); !errors.Is(err, errBroken) {
			t.Errorf("a batch that cannot lock the older task: %v", err)
		}
	}
	fail = ""
	if _, err := update(h, agent, "ERG-404", 1, domain.Input{"external_ref": "r"}); codeOf(err) != domain.CodeNotFound {
		t.Errorf("a change of external_ref on no task: %v", err)
	}
	own := domain.Input{"external_ref": "r", "parent_id": older.ID}
	if _, err := update(h, agent, older.Key, older.Version, own); codeOf(err) != domain.CodeCycle {
		t.Errorf("a task put under itself: %v", err)
	}
}

// A store failure while a parent or the levels below a task are read is the write's error; a parent
// with an open attempt takes no child (PC-3).
func TestSplitStoreFailuresAndAHeldParent(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	parent := filed(t, h, agent, domain.Input{"title": "parent"})
	other := filed(t, h, agent, domain.Input{"title": "other"})
	newKid := ops.TaskInput{Fields: domain.Input{"title": "c", "parent_id": parent.ID}}
	fail = "Held"
	if _, err := h.CreateTask(context.Background(), agent, newKid); codeOf(err) != domain.CodeTaskHeld {
		t.Errorf("a held parent: %v", err)
	}
	fail = "Task"
	if _, err := h.CreateTask(context.Background(), agent, newKid); !errors.Is(err, errBroken) {
		t.Errorf("reading the parent: %v", err)
	}
	fail = "ListTasks"
	if _, err := update(h, agent, other.Key, other.Version, domain.Input{"parent_id": parent.ID}); !errors.Is(err, errBroken) {
		t.Errorf("reading the levels below: %v", err)
	}
}
