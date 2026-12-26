package postgres_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestWritesThatShareTagsAndPlacesNeverDeadlock is TS-4 for 01#7.3 (ERG-2525): the order's lock, then
// rows, then tags. Each pair takes two of them, and took them the other way round before.
func TestWritesThatShareTagsAndPlacesNeverDeadlock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	batch := func(core *ops.Core, items ...domain.BatchItem) func() error {
		return func() error {
			_, err := core.CreateTaskBatch(ctx, c, ops.TaskBatch{Items: items})
			return err
		}
	}
	item := func(name string, tags ...string) domain.BatchItem {
		return domain.BatchItem{LocalName: name, Fields: domain.Input{"title": name, "tags": tags}}
	}
	under := func(it domain.BatchItem, parent string) domain.BatchItem {
		it.Parent = &parent
		return it
	}
	update := func(core *ops.Core, task domain.Task, fields domain.Input) func() error {
		return func() error {
			_, err := core.UpdateTask(ctx, c, ops.TaskUpdate{Task: task.Key, Fields: fields, ExpectedVersion: &task.Version})
			return err
		}
	}
	for name, run := range map[string]func(core *ops.Core, p, child domain.Task, tag string) (a, b func() error){
		"batch, create": func(core *ops.Core, _, _ domain.Task, tag string) (a, b func() error) {
			return batch(core, item("a"), item("b", tag)), func() error {
				_, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "x", "tags": []string{tag}}})
				return err
			}
		},
		"batch, tag two": func(core *ops.Core, p, _ domain.Task, tag string) (a, b func() error) {
			return batch(core, item("a", tag+"z"), item("b", tag+"a")), func() error {
				_, err := core.TagTask(ctx, c, ops.TaskTagInput{Task: p.Key, Names: []string{tag + "a", tag + "z"}})
				return err
			}
		},
		"batch under a task, change its external_ref and priority": func(core *ops.Core, p, _ domain.Task, tag string) (a, b func() error) {
			return batch(core, item("a"), under(item("b"), p.Key)), update(core, p, domain.Input{"external_ref": tag, "priority": string(domain.PriorityHigh)})
		},
		"batch under a task, change its external_ref and tags": func(core *ops.Core, p, _ domain.Task, tag string) (a, b func() error) {
			return batch(core, item("a", tag), under(item("b"), p.Key)), update(core, p, domain.Input{"external_ref": tag, "tags": []string{tag}})
		},
		"tag a child, change the parent's external_ref and tags": func(core *ops.Core, p, child domain.Task, tag string) (a, b func() error) {
			return func() error {
				_, err := core.TagTask(ctx, c, ops.TaskTagInput{Task: child.Key, Names: []string{tag}})
				return err
			}, update(core, p, domain.Input{"external_ref": tag, "tags": []string{tag}})
		},
		"put a task under its child, change the child's external_ref": func(core *ops.Core, p, child domain.Task, tag string) (a, b func() error) {
			return update(core, p, domain.Input{"external_ref": tag + "p", "parent_id": child.ID}), update(core, child, domain.Input{"external_ref": tag})
		},
		"batch linked to a task, move it": func(core *ops.Core, p, _ domain.Task, _ string) (a, b func() error) {
			linked := item("b")
			linked.Links = []domain.BatchLink{{To: p.Key, Kind: domain.LinkRelatedTo}}
			top := domain.PriorityHigh
			return batch(core, item("a"), linked), func() error {
				_, err := core.MoveTask(ctx, c, ops.TaskMove{Task: p.Key, Move: domain.MoveInput{Top: &top}, ExpectedVersion: &p.Version})
				return err
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			core := newCore(t, scratchDatabase(t))
			races(64, func(int) (a, b func() error) {
				p, child := family(t, core, c)
				return run(core, p, child, "t"+randomSuffix())
			}, func(pass int, a, b error) {
				for _, err := range []error{a, b} {
					// The batch may touch the task first; a task under its own child is refused.
					if err != nil && !codeIs(err, domain.CodeVersionConflict) && !codeIs(err, domain.CodeCycle) {
						t.Fatalf("pass %d: %v; %v", pass, a, b)
					}
				}
			})
		})
	}
}

// TestTwoWritesOfOneExternalRefNameTheDuplicate is TS-4 for the unique external_ref (ERG-2603): two
// tasks are given the same new one at once; one write wins and the other is refused duplicate.
func TestTwoWritesOfOneExternalRefNameTheDuplicate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	fields := func(ref string) domain.Input { return domain.Input{"title": "new", "external_ref": ref} }
	update := func(core *ops.Core, task domain.Task, ref string) error {
		_, err := core.UpdateTask(ctx, c, ops.TaskUpdate{Task: task.Key, Fields: domain.Input{"external_ref": ref}, ExpectedVersion: &task.Version})
		return err
	}
	for name, other := range map[string]func(core *ops.Core, task domain.Task, ref string) error{
		"a batch": func(core *ops.Core, _ domain.Task, ref string) error {
			_, err := core.CreateTaskBatch(ctx, c, ops.TaskBatch{Items: []domain.BatchItem{{LocalName: "a", Fields: fields(ref)}}})
			return err
		},
		"a create": func(core *ops.Core, _ domain.Task, ref string) error {
			_, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: fields(ref)})
			return err
		},
		"an update": update,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			core := newCore(t, scratchDatabase(t))
			races(64, func(int) (a, b func() error) {
				one, _ := family(t, core, c)
				two, _ := family(t, core, c) // no kin: a child's row lock would share its parent's
				ref := "ref-" + randomSuffix()
				return func() error { return other(core, one, ref) }, func() error { return update(core, two, ref) }
			}, func(pass int, a, b error) {
				if first := a == nil && codeIs(b, domain.CodeDuplicate); first == (b == nil && codeIs(a, domain.CodeDuplicate)) {
					t.Fatalf("pass %d: %s: %v; the update: %v; want one of them refused duplicate", pass, name, a, b)
				}
			})
		})
	}
}
