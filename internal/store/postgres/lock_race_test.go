package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestWritesToAParentAndItsChildNeverDeadlock is TS-4 for 01#7.3 (ERG-2525): a write to a child ends
// with a foreign key check on its parent while it holds event_counter, so a write that holds the
// parent and waits for the counter, or for the child, must not block that check. The store's plain
// unit does not retry, so a deadlock is an error here.
func TestWritesToAParentAndItsChildNeverDeadlock(t *testing.T) {
	core, ctx := newCore(t, scratchSchema(t)), context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	for name, write := range map[string]func(parent domain.Task) error{
		"cascade drop": func(p domain.Task) error {
			_, err := core.DropTask(ctx, c, ops.TaskDrop{Task: p.Key, Drop: domain.DropInput{Resolution: domain.ResolutionObsolete}, Reason: new("not needed"), Cascade: true})
			return err
		},
		"tag": func(p domain.Task) error {
			_, err := core.TagTask(ctx, c, ops.TaskTagInput{Task: p.Key, Names: []string{"parent"}})
			return err
		},
		"external_ref": func(p domain.Task) error {
			_, err := core.UpdateTask(ctx, c, ops.TaskUpdate{Task: p.Key, Fields: domain.Input{"external_ref": "ref " + p.Key}, ExpectedVersion: &p.Version})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			for pass := range 60 {
				p, child := family(t, core, c)
				var tagErr error
				var wg sync.WaitGroup
				wg.Go(func() {
					time.Sleep(time.Duration(pass%12) * 250 * time.Microsecond)
					_, tagErr = core.TagTask(ctx, c, ops.TaskTagInput{Task: child.Key, Names: []string{"child"}})
				})
				err := write(p)
				wg.Wait()
				if err != nil || tagErr != nil {
					t.Fatalf("pass %d: the parent: %v; the child's tag: %v", pass, err, tagErr)
				}
			}
		})
	}
}

// TestANamedClaimNeverTakesATaskThatGetsAChild is TS-4 for PC-3: at the same moment a task is claimed
// by name and given a child; one of the two is refused.
func TestANamedClaimNeverTakesATaskThatGetsAChild(t *testing.T) {
	core, ctx := newCore(t, scratchSchema(t)), context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.SaveLane(ctx, c, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "race", Name: "race"}}); err != nil {
		t.Fatal(err)
	}
	for pass, key := range fileReady(t, core, 60, "race") {
		p, err := core.GetTask(ctx, c, key)
		if err != nil {
			t.Fatal(err)
		}
		var childErr error
		var wg sync.WaitGroup
		wg.Go(func() {
			time.Sleep(time.Duration(pass%12) * 250 * time.Microsecond)
			_, childErr = core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "child", "parent_id": p.ID}})
		})
		_, claimErr := core.ClaimTask(ctx, c, ops.QueueClaim{Task: &key})
		wg.Wait()
		claimed := claimErr == nil && codeIs(childErr, domain.CodeTaskHeld)
		if filed := childErr == nil && codeIs(claimErr, domain.CodeNotEligible); claimed == filed {
			t.Fatalf("pass %d: the claim: %v; the child: %v; want one of them refused", pass, claimErr, childErr)
		}
	}
}

// family files a parent and its child.
func family(t *testing.T, core *ops.Core, c domain.Caller) (parent, child domain.Task) {
	t.Helper()
	parent, err := core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": "parent"}})
	if err == nil {
		child, err = core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": fmt.Sprintf("child of %s", parent.Key), "parent_id": parent.ID}})
	}
	if err != nil {
		t.Fatal(err)
	}
	return parent, child
}
