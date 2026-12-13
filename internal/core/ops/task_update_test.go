package ops_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func update(h harness.Core, c domain.Caller, task string, version int64, in domain.Input) (ops.TaskUpdated, error) {
	return h.UpdateTask(context.Background(), c, ops.TaskUpdate{Task: task, Fields: in, ExpectedVersion: &version, Reason: new("enrich")})
}

// TestUpdateTaskWritesOneEventWithEachChangedField: the changed fields before and after, the
// version up by one, the answer carrying the event's seq; the same input again writes nothing.
func TestUpdateTaskWritesOneEventWithEachChangedField(t *testing.T) {
	h := harness.NewCore(t)
	task, _ := create(t, h, "", domain.Input{"title": "First", "tags": []string{"a"}})
	in := domain.Input{"title": "Renamed", "project": "ergon", "tags": []string{"a", "new-tag"}, "external_ref": "ext-9", "lane": domain.LaneAny}
	got, err := update(h, filer, task.Key, 1, in)
	if want := []string{"title", "external_ref", "tags", "project", "lane"}; err != nil || !slices.Equal(got.Changed, want) {
		t.Fatalf("changed %v (%v), want %v", got.Changed, err, want)
	}
	if got.Task.Version != 2 || got.Task.LastEventSeq != 2 || got.Task.Key != "ERG-1" {
		t.Errorf("answer: %+v", got.Task)
	}
	events, _ := h.Store.Events(context.Background(), ops.EventQuery{Through: highWater(t, h), Limit: 10})
	if e := events[len(events)-1]; e.Action != ops.OpTaskUpdate || *e.TaskVersion != 2 || len(e.Changes) != 5 || *e.Reason != "enrich" {
		t.Errorf("event: %+v", e)
	}
	again, err := update(h, filer, task.ID.String(), 2, in)
	if err != nil || len(again.Changed) != 0 || again.Task.Version != 2 || highWater(t, h) != 2 {
		t.Errorf("the same input again: %+v, %v; want no change and no event", again, err)
	}
}

func TestUpdateTaskRefuses(t *testing.T) {
	h := harness.NewCore(t)
	task, _ := create(t, h, "", domain.Input{"title": "First", "external_ref": "taken", "owner_words": "the owner's words"})
	other, _ := create(t, h, "", domain.Input{"title": "Second"})
	stale, one := int64(0), int64(1)
	for _, c := range []struct {
		name string
		in   ops.TaskUpdate
		code domain.Code
	}{
		{"a field Ergon sets", ops.TaskUpdate{Task: task.Key, Fields: domain.Input{"status": "done"}, ExpectedVersion: &one}, domain.CodeFieldNotWritable},
		{"no version", ops.TaskUpdate{Task: task.Key, Fields: domain.Input{"title": "x"}}, domain.CodeValidationFailed},
		{"no such task", ops.TaskUpdate{Task: "ERG-404", Fields: domain.Input{"title": "x"}, ExpectedVersion: &one}, domain.CodeNotFound},
		{"a stale version", ops.TaskUpdate{Task: task.Key, Fields: domain.Input{"title": "x"}, ExpectedVersion: &stale}, domain.CodeVersionConflict},
		{"the owner's words changed by an agent", ops.TaskUpdate{Task: task.Key, Fields: domain.Input{"owner_words": "other"}, ExpectedVersion: &one}, domain.CodeFieldNotWritable},
		{"another task's external_ref", ops.TaskUpdate{Task: other.Key, Fields: domain.Input{"external_ref": "taken"}, ExpectedVersion: &one}, domain.CodeDuplicate},
		{"an unknown lane", ops.TaskUpdate{Task: other.Key, Fields: domain.Input{"lane": "nope"}, ExpectedVersion: &one}, domain.CodeValidationFailed},
	} {
		before := highWater(t, h)
		_, err := h.UpdateTask(context.Background(), filer, c.in)
		if r, ok := domain.RefusalOf(err); !ok || r.Code != c.code || highWater(t, h) != before {
			t.Errorf("%s: %v, want %s and nothing written", c.name, err, c.code)
		}
	}
}

// TestOwnerWordsChangeOnlyForTheOwner (P-01 criterion 3): the owner changes them, itself or
// through relay, and the old text stays in the event's changes.
func TestOwnerWordsChangeOnlyForTheOwner(t *testing.T) {
	h := harness.NewCore(t)
	relay := harness.Agent(5)
	relay.Handle, relay.Capabilities = "relay-agent", append(relay.Capabilities, domain.CapRelay)
	if err := h.Store.PutActor(context.Background(), relay); err != nil {
		t.Fatal(err)
	}
	task, _ := create(t, h, "", domain.Input{"title": "Words", "owner_words": "first"})
	owner := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI}
	relayed := domain.Caller{ActorID: relay.ID, Surface: domain.SurfaceMCP, OnBehalfOf: domain.OwnerHandle}
	for i, c := range []domain.Caller{owner, relayed} {
		words := []string{"second", "third"}[i]
		got, err := update(h, c, task.Key, int64(i)+1, domain.Input{"owner_words": words})
		if err != nil || *got.Task.OwnerWords != words {
			t.Fatalf("change %d: %+v, %v", i, got, err)
		}
	}
	events, _ := h.Store.Events(context.Background(), ops.EventQuery{Through: highWater(t, h), Limit: 10})
	last := events[len(events)-1]
	if string(last.Changes[0].Before) != `"second"` || last.OnBehalfOf == nil || *last.OnBehalfOf != domain.OwnerActorID() {
		t.Errorf("the relayed change: %+v", last)
	}
}

// TestAStaleUpdateNamesTheFieldsChangedSince (04#5): the conflict carries the stored version and
// the fields changed after the version sent, in table order, and writes nothing.
func TestAStaleUpdateNamesTheFieldsChangedSince(t *testing.T) {
	h := harness.NewCore(t)
	task, _ := create(t, h, "", domain.Input{"title": "First"})
	for v, in := range []domain.Input{{"priority": "high"}, {"title": "Second"}, {"tags": []string{"x"}}} {
		if _, err := update(h, filer, task.Key, int64(v)+1, in); err != nil {
			t.Fatal(err)
		}
	}
	before := highWater(t, h)
	_, err := update(h, filer, task.Key, 2, domain.Input{"title": "Mine"})
	r, ok := domain.RefusalOf(err)
	if !ok || r.Code != domain.CodeVersionConflict || r.Version != 4 || !slices.Equal(r.ChangedFields, []string{"title", "tags"}) || highWater(t, h) != before {
		t.Errorf("stale update: %d %v, want version_conflict at 4 naming title and tags, nothing written", r.Version, r.ChangedFields)
	}
	if _, err = update(h, filer, task.Key, 9, domain.Input{"title": "Mine"}); err == nil {
		t.Error("a version ahead of the task's was taken")
	}
}

// TestAConflictReadsEveryPageOfTheHistory: changed_fields come from all of the task's events,
// past one page of them.
func TestAConflictReadsEveryPageOfTheHistory(t *testing.T) {
	h := harness.NewCore(t)
	task, _ := create(t, h, "", domain.Input{"title": "Paged"})
	if _, err := update(h, filer, task.Key, 1, domain.Input{"scope": "first"}); err != nil {
		t.Fatal(err)
	}
	for v := int64(2); v <= ops.PageMax+2; v++ {
		if _, err := update(h, filer, task.Key, v, domain.Input{"title": fmt.Sprintf("title %d", v)}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := update(h, filer, task.Key, 1, domain.Input{"priority": "high"})
	if r, ok := domain.RefusalOf(err); !ok || !slices.Equal(r.ChangedFields, []string{"title", "scope"}) {
		t.Errorf("changed fields %+v, want title and scope", r)
	}
}
