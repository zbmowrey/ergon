package postgres_test

import (
	"context"
	"sync"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestAParentDroppedWhileAChildComesNeverKeepsItOpen is TS-4 for PC-7 (ERG-2433): on two
// connections at the same moment a parent is dropped, with cascade or without, and a child is filed
// under it, moved there or reopened there. Whoever is second sees the first. Without the parent's
// row lock both land, and the child stays open under a closed parent.
func TestAParentDroppedWhileAChildComesNeverKeepsItOpen(t *testing.T) {
	core, ctx, reason := newCore(t, scratchSchema(t)), context.Background(), new("not needed")
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	must := func(task domain.Task, err error) domain.Task {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	file := func(fields domain.Input) (domain.Task, error) {
		return core.CreateTask(ctx, c, ops.TaskInput{Fields: fields})
	}
	comes := []func(under domain.Input) func() (domain.Task, error){
		func(under domain.Input) func() (domain.Task, error) {
			return func() (domain.Task, error) { return file(under) }
		},
		func(under domain.Input) func() (domain.Task, error) {
			in := ops.TaskUpdate{Task: must(file(domain.Input{"title": "loose"})).Key, Fields: under, ExpectedVersion: new(int64(1))}
			return func() (domain.Task, error) { got, err := core.UpdateTask(ctx, c, in); return got.Task, err }
		},
		func(under domain.Input) func() (domain.Task, error) {
			shut := must(core.CloseTask(ctx, c, ops.TaskClose{Task: must(file(under)).Key, Reason: reason}))
			return func() (domain.Task, error) { return core.ReopenTask(ctx, c, ops.TaskReopen{Task: shut.Key}) }
		},
	}
	for pass := range 36 {
		parent := must(file(domain.Input{"title": "parent"}))
		come := comes[pass%3](domain.Input{"title": "child", "parent_id": parent.ID})
		var child domain.Task
		var comeErr, goErr error
		var wg sync.WaitGroup
		wg.Go(func() { child, comeErr = come() })
		_, goErr = core.DropTask(ctx, c, ops.TaskDrop{Task: parent.Key, Drop: domain.DropInput{Resolution: domain.ResolutionObsolete}, Reason: reason, Cascade: pass%2 == 0})
		wg.Wait()
		if codeIs(comeErr, domain.CodeValidationFailed) && goErr == nil {
			continue // the parent went first
		}
		if comeErr != nil || (goErr != nil && !codeIs(goErr, domain.CodeOpenChildren)) {
			t.Fatalf("pass %d: the child: %v; the parent: %v", pass, comeErr, goErr)
		}
		if must(core.GetTask(ctx, c, child.Key)).Status.Open() && !must(core.GetTask(ctx, c, parent.Key)).Status.Open() {
			t.Fatalf("pass %d: %s is open under the closed %s", pass, child.Key, parent.Key)
		}
	}
}

func codeIs(err error, code domain.Code) bool {
	r, ok := domain.RefusalOf(err)
	return ok && r.Code == code
}
