package ops_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func child(h harness.Core, parent domain.Task, fields domain.Input, inherit ...string) (domain.Task, error) {
	fields["parent_id"] = parent.ID
	return h.CreateTask(context.Background(), filer, ops.TaskInput{Fields: fields, Inherit: inherit})
}

func fieldOf(err error) string {
	if r, ok := domain.RefusalOf(err); ok && len(r.Fields) > 0 {
		return r.Fields[0].Field + " " + string(r.Fields[0].Code)
	}
	return ""
}

// copiedAsAsked: classification and contract from the parent, its own repo kept, no tags or lane.
func copiedAsAsked(got domain.Task) bool {
	same := func(p *string, want string) bool { return p != nil && *p == want }
	return same(got.Project, "ergon") && same(got.Repo, "own") && same(got.Area, "a") && same(got.Goal, "g") && same(got.Scope, "s") &&
		len(got.Tags) == 0 && got.Lane == nil
}

// PC-6: the groups asked for are copied from the parent where the call sets none; others are not;
// a later edit of either does not reach the other.
func TestSplitInheritCopiesTheGroupsOnce(t *testing.T) {
	h := harness.NewCore(t)
	parent := filed(t, h, filer, domain.Input{"title": "big", "project": "ergon", "repo": "r", "area": "a", "tags": []string{"x"}, "lane": domain.LaneAny, "goal": "g", "scope": "s"})
	got, err := child(h, parent, domain.Input{"title": "piece", "repo": "own"}, ops.InheritClassification, ops.InheritContract)
	if err != nil {
		t.Fatal(err)
	}
	if !copiedAsAsked(got) {
		t.Errorf("child: project %v repo %v area %v goal %v scope %v tags %v lane %v", got.Project, got.Repo, got.Area, got.Goal, got.Scope, got.Tags, got.Lane)
	}
	tagged, err := child(h, parent, domain.Input{"title": "tagged"}, ops.InheritTags, ops.InheritLane)
	if err != nil || !slices.Equal(tagged.Tags, []string{"x"}) || tagged.Lane == nil || *tagged.Lane != domain.LaneAny {
		t.Fatalf("tags and lane: %+v %v", tagged, err)
	}
	if _, err = update(h, filer, parent.Key, parent.Version, domain.Input{"goal": "changed"}); err != nil {
		t.Fatal(err)
	}
	again, err := h.GetTask(context.Background(), filer, got.Key)
	if err != nil || *again.Goal != "g" {
		t.Errorf("the parent's edit reached the child: %v %v", again.Goal, err)
	}
}

func TestSplitInheritIsRefusedWithoutAParentOrForAnUnknownGroup(t *testing.T) {
	h := harness.NewCore(t)
	parent := filed(t, h, filer, domain.Input{"title": "p"})
	_, err := h.CreateTask(context.Background(), filer, ops.TaskInput{Fields: domain.Input{"title": "orphan"}, Inherit: []string{ops.InheritTags}})
	if fieldOf(err) != "inherit not_allowed" {
		t.Errorf("inherit without a parent: %v", err)
	}
	if _, err = child(h, parent, domain.Input{"title": "c"}, "colour"); fieldOf(err) != "inherit not_allowed" {
		t.Errorf("an unknown group: %v", err)
	}
	gone := domain.Task{ID: harness.Agent(1).ID}
	if _, err = child(h, gone, domain.Input{"title": "c"}); fieldOf(err) != "parent_id no_such_row" {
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

// PC-5 and 02#15: a parent's children with their status, and their counts derived on read.
func TestSplitTheParentListsAndCountsItsChildren(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	parent := filed(t, h, agent, domain.Input{"title": "parent"})
	plain, err := h.GetTaskWith(context.Background(), agent, parent.Key, []string{ops.IncludeChildren})
	if err != nil || plain.Children != nil || len(plain.ChildList) != 0 {
		t.Fatalf("no children yet: %+v %v", plain, err)
	}
	kids := make([]domain.Task, 0, 3)
	for range 3 {
		kids = append(kids, filed(t, h, agent, domain.Input{"title": "kid", "parent_id": parent.ID}))
	}
	if _, err = closeTask(h, agent, kids[0].Key); err != nil {
		t.Fatal(err)
	}
	got, err := h.GetTaskWith(context.Background(), agent, parent.Key, []string{ops.IncludeChildren})
	if err != nil || got.Children == nil || *got.Children != (ops.ChildCounts{Total: 3, Open: 2, Done: 1}) || got.Children.Closable() {
		t.Fatalf("counts: %+v %v", got.Children, err)
	}
	if len(got.ChildList) != 3 || got.ChildList[0].Key != kids[0].Key || got.ChildList[0].Status != domain.StatusDone {
		t.Errorf("list: %+v", got.ChildList)
	}
	countsWithoutList(t, h, agent, parent.Key)
}

// countsWithoutList: a parent read without include=children still has its counts, and no list.
func countsWithoutList(t *testing.T, h harness.Core, agent domain.Caller, key string) {
	t.Helper()
	bare, err := h.GetTaskWith(context.Background(), agent, key, nil)
	if err != nil || bare.Children == nil || bare.ChildList != nil {
		t.Errorf("without include: %+v %v", bare, err)
	}
}

func TestSplitAParentWithEveryChildClosedIsClosable(t *testing.T) {
	if !(ops.ChildCounts{Total: 2, Done: 1, Dropped: 1}).Closable() || (ops.ChildCounts{}).Closable() {
		t.Error("closable is not: has children and none is open")
	}
}

// A store failure while a parent or its children are read is the write's or the read's error; a
// parent with an open attempt takes no child (PC-3); a dropped child is counted as dropped.
func TestSplitStoreFailuresAndAHeldParent(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	parent := filed(t, h, agent, domain.Input{"title": "parent"})
	kid := filed(t, h, agent, domain.Input{"title": "kid", "parent_id": parent.ID})
	other := filed(t, h, agent, domain.Input{"title": "other"})
	if _, err := h.DropTask(context.Background(), agent, ops.TaskDrop{Task: kid.Key, Drop: domain.DropInput{Resolution: domain.ResolutionObsolete}, Reason: new("not needed")}); err != nil {
		t.Fatal(err)
	}
	if got, err := h.GetTaskWith(context.Background(), agent, parent.Key, nil); err != nil || *got.Children != (ops.ChildCounts{Total: 1, Dropped: 1}) {
		t.Errorf("a dropped child: %+v %v", got.Children, err)
	}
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
	if _, err := h.GetTaskWith(context.Background(), agent, parent.Key, nil); !errors.Is(err, errBroken) {
		t.Errorf("reading the children: %v", err)
	}
	if _, err := update(h, agent, other.Key, other.Version, domain.Input{"parent_id": parent.ID}); !errors.Is(err, errBroken) {
		t.Errorf("reading the levels below: %v", err)
	}
}
