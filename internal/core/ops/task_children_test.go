package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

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

// A dropped child is counted as dropped; a store failure while the children are read is the read's
// error.
func TestSplitADroppedChildAndAStoreFailure(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	parent := filed(t, h, agent, domain.Input{"title": "parent"})
	kid := filed(t, h, agent, domain.Input{"title": "kid", "parent_id": parent.ID})
	if _, err := h.DropTask(context.Background(), agent, ops.TaskDrop{Task: kid.Key, Drop: domain.DropInput{Resolution: domain.ResolutionObsolete}, Reason: new("not needed")}); err != nil {
		t.Fatal(err)
	}
	if got, err := h.GetTaskWith(context.Background(), agent, parent.Key, nil); err != nil || *got.Children != (ops.ChildCounts{Total: 1, Dropped: 1}) {
		t.Errorf("a dropped child: %+v %v", got.Children, err)
	}
	fail = "ListTasks"
	if _, err := h.GetTaskWith(context.Background(), agent, parent.Key, nil); !errors.Is(err, errBroken) {
		t.Errorf("reading the children: %v", err)
	}
}
