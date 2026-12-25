package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// races runs two writes at the same moment for some passes, each a little later than the other in
// turn, and gives check their errors. The store's plain unit does not retry, so a deadlock is one.
func races(passes int, pair func(pass int) (a, b func() error), check func(pass int, a, b error)) {
	for pass := range passes {
		a, b := pair(pass)
		var errA, errB error
		var wg sync.WaitGroup
		wg.Go(func() {
			time.Sleep(time.Duration(pass%16) * 150 * time.Microsecond)
			errA = a()
		})
		wg.Go(func() {
			time.Sleep(time.Duration(pass/16%4) * 150 * time.Microsecond)
			errB = b()
		})
		wg.Wait()
		check(pass, errA, errB)
	}
}

// TestWritesThatMeetAtAParentNeverDeadlock is TS-4 for 01#7.3 (ERG-2525): a write to a child ends
// with a foreign key check on its parent while it holds event_counter, and a link's insert checks
// both ends before it locks one, so a write that holds the row must not wait for either.
func TestWritesThatMeetAtAParentNeverDeadlock(t *testing.T) {
	core, ctx := newCore(t, scratchSchema(t)), context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	tag := func(task domain.Task) error {
		_, err := core.TagTask(ctx, c, ops.TaskTagInput{Task: task.Key, Names: []string{"t"}})
		return err
	}
	link := func(p, child domain.Task) error {
		_, err := core.AddLink(ctx, c, ops.LinkAdd{Link: domain.LinkInput{From: p.Key, To: child.Key, Kind: domain.LinkRelatedTo}})
		return err
	}
	drop := func(p domain.Task) error {
		_, err := core.DropTask(ctx, c, ops.TaskDrop{Task: p.Key, Drop: domain.DropInput{Resolution: domain.ResolutionObsolete}, Reason: new("not needed"), Cascade: true})
		return err
	}
	ref := func(p domain.Task) error {
		_, err := core.UpdateTask(ctx, c, ops.TaskUpdate{Task: p.Key, Fields: domain.Input{"external_ref": "ref " + p.Key}, ExpectedVersion: &p.Version})
		return err
	}
	for name, run := range map[string]func(p, child domain.Task) (a, b func() error){
		"cascade drop, tag a child": func(p, child domain.Task) (a, b func() error) {
			return func() error { return drop(p) }, func() error { return tag(child) }
		},
		"tag, tag a child": func(p, child domain.Task) (a, b func() error) {
			return func() error { return tag(p) }, func() error { return tag(child) }
		},
		"external_ref, tag a child": func(p, child domain.Task) (a, b func() error) {
			return func() error { return ref(p) }, func() error { return tag(child) }
		},
		"external_ref, link": func(p, child domain.Task) (a, b func() error) {
			return func() error { return ref(p) }, func() error { return link(p, child) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			races(64, func(int) (a, b func() error) { return run(family(t, core, c)) }, func(pass int, a, b error) {
				if a != nil || b != nil {
					t.Fatalf("pass %d: the parent: %v; the other: %v", pass, a, b)
				}
			})
		})
	}
}

// TestAClaimNeverTakesATaskThatGetsAChild is TS-4 for PC-3: at the same moment a task is claimed, by
// name or by a pull, and given a child; one of the two finds the other.
func TestAClaimNeverTakesATaskThatGetsAChild(t *testing.T) {
	core, ctx := newCore(t, scratchSchema(t)), context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.SaveLane(ctx, c, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "race", Name: "race"}}); err != nil {
		t.Fatal(err)
	}
	for name, claim := range map[string]func(key string) ops.QueueClaim{
		"by name": func(key string) ops.QueueClaim { return ops.QueueClaim{Task: &key} },
		"a pull":  func(string) ops.QueueClaim { return ops.QueueClaim{Lane: new("race")} },
	} {
		t.Run(name, func(t *testing.T) {
			var got ops.ClaimAnswer
			races(64, func(int) (a, b func() error) {
				key := fileReady(t, core, 1, "race")[0]
				p, err := core.GetTask(ctx, c, key)
				if err != nil {
					t.Fatal(err)
				}
				return func() error {
						_, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "child", "parent_id": p.ID}})
						return err
					}, func() (err error) {
						got, err = core.ClaimTask(ctx, c, claim(key))
						return err
					}
			}, func(pass int, child, claimed error) {
				none := codeIs(claimed, domain.CodeNotEligible) || claimed == nil && !got.Claimed
				if held := codeIs(child, domain.CodeTaskHeld) && claimed == nil && got.Claimed; held == (child == nil && none) {
					t.Fatalf("pass %d: the child: %v; the claim: %v, claimed %v; want one of them refused", pass, child, claimed, got.Claimed)
				}
			})
		})
	}
}

// family files a parent and its child.
func family(t *testing.T, core *ops.Core, c domain.Caller) (parent, child domain.Task) {
	t.Helper()
	parent, err := core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": "parent"}})
	if err == nil {
		child, err = core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": "child", "parent_id": parent.ID}})
	}
	if err != nil {
		t.Fatal(err)
	}
	return parent, child
}
