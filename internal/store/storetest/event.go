package storetest

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var eventCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"EventRoundTripsEveryField", eventRoundTrip},
	{"EventSeqCountsFromOneAndStampsTheTask", eventSeqs},
	{"EventSeqOfARolledBackUnitIsGivenAgain", eventSeqRollsBack},
	{"EventsAreFilteredAndPaged", eventsFiltered},
	{"StatusMovesAreByTaskOldestFirstWithParents", statusMoves},
}

// fullEvent is an event about task with a value in every field.
func fullEvent(task domain.Task) domain.Event {
	text := func(s string) *string { return &s }
	other := uuid.Must(uuid.NewV7())
	version := task.Version
	return domain.Event{
		ID: uuid.Must(uuid.NewV7()), OccurredAt: at.Add(time.Microsecond), Actor: user, OnBehalfOf: &other,
		SessionRef: text("session ü"), WorkerLabel: text("alpha"), Surface: domain.SurfaceMCP,
		Action: domain.OpTaskCreate, Entity: domain.EntityTask, EntityID: task.ID, TaskID: &task.ID, AttemptID: &other,
		Changes: []domain.Change{
			{Field: fTitle, Before: json.RawMessage("null"), After: json.RawMessage(`"A \"task\""`)},
			{Field: fTags, Before: json.RawMessage(`["a"]`), After: json.RawMessage(`["a","b"]`)},
		},
		Reason: text("because"), FromStatus: new(domain.StatusInbox), ToStatus: new(domain.StatusReady),
		TaskVersion: &version, RequestID: text("req-1"), IdempotencyKey: text("key-1"),
	}
}

// bareEvent is an event about no task, with every nullable field null.
func bareEvent(action string, entity domain.Entity) domain.Event {
	return domain.Event{
		ID: uuid.Must(uuid.NewV7()), OccurredAt: at, Actor: user, Surface: domain.SurfaceSystem,
		Action: action, Entity: entity, EntityID: uuid.Must(uuid.NewV7()), Changes: []domain.Change{},
	}
}

func appendEvent(t *testing.T, s Subject, e domain.Event) int64 {
	t.Helper()
	var seq int64
	err := s.Unit.Do(context.Background(), func(ctx context.Context) (err error) {
		seq, err = s.Events.AppendEvent(ctx, e)
		return err
	})
	if err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	return seq
}

func allEvents(t *testing.T, s Subject, q ops.EventQuery) []domain.Event {
	t.Helper()
	if q.Through == 0 {
		q.Through = 1 << 62
	}
	if q.Limit == 0 {
		q.Limit = 1000
	}
	events, err := s.Events.Events(context.Background(), q)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	return events
}

// sameEvent compares events field by field; the changes' JSON by meaning.
func sameEvent(t *testing.T, got, want domain.Event) {
	t.Helper()
	gc, wc := got.Changes, want.Changes
	got.Changes, want.Changes = nil, nil
	if !got.OccurredAt.Equal(want.OccurredAt) || got.OccurredAt.Location() != time.UTC {
		t.Errorf("occurred_at: got %v, want %v in UTC", got.OccurredAt, want.OccurredAt)
	}
	got.OccurredAt = want.OccurredAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("event: got %+v, want %+v", got, want)
	}
	if len(gc) != len(wc) {
		t.Fatalf("changes: got %d, want %d", len(gc), len(wc))
	}
	for i := range wc {
		var gb, wb, ga, wa any
		_ = json.Unmarshal(gc[i].Before, &gb)
		_ = json.Unmarshal(wc[i].Before, &wb)
		_ = json.Unmarshal(gc[i].After, &ga)
		_ = json.Unmarshal(wc[i].After, &wa)
		if gc[i].Field != wc[i].Field || !reflect.DeepEqual(gb, wb) || !reflect.DeepEqual(ga, wa) {
			t.Errorf("change %d: got %s %s -> %s, want %s %s -> %s", i,
				gc[i].Field, gc[i].Before, gc[i].After, wc[i].Field, wc[i].Before, wc[i].After)
		}
	}
}

func eventRoundTrip(t *testing.T, s Subject) {
	task := newTask(t, 1, domain.Input{})
	insertTask(t, s, task)
	want := fullEvent(task)
	want.Seq = appendEvent(t, s, want)
	got := allEvents(t, s, ops.EventQuery{})
	if len(got) != 1 {
		t.Fatalf("%d events, want 1", len(got))
	}
	sameEvent(t, got[0], want)
	bare := bareEvent("setting.set", domain.EntitySetting)
	bare.Seq = appendEvent(t, s, bare)
	sameEvent(t, allEvents(t, s, ops.EventQuery{After: want.Seq})[0], bare)
}

func eventSeqs(t *testing.T, s Subject) {
	ctx := context.Background()
	if high, err := s.Events.HighWaterSeq(ctx); err != nil || high != 0 {
		t.Fatalf("an empty store: high water %d, %v", high, err)
	}
	task := newTask(t, 1, domain.Input{})
	insertTask(t, s, task)
	for want := int64(1); want <= 3; want++ {
		if seq := appendEvent(t, s, fullEvent(task)); seq != want {
			t.Errorf("event %d took seq %d", want, seq)
		}
	}
	if high, err := s.Events.HighWaterSeq(ctx); err != nil || high != 3 {
		t.Errorf("high water %d, %v; want 3", high, err)
	}
	if got := getTask(t, s, task.ID).LastEventSeq; got != 3 {
		t.Errorf("the task's last_event_seq is %d, want 3", got)
	}
	appendEvent(t, s, bareEvent("setting.set", domain.EntitySetting))
	if got := getTask(t, s, task.ID).LastEventSeq; got != 3 {
		t.Errorf("an event about no task moved the task's last_event_seq to %d", got)
	}
}

// eventSeqRollsBack: a seq taken by a unit that rolls back is given to the next event, so a gap
// always means a missed event (S-12 criterion 2, AR-08).
func eventSeqRollsBack(t *testing.T, s Subject) {
	first := appendEvent(t, s, bareEvent("a", domain.EntitySetting))
	_ = s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if _, err := s.Events.AppendEvent(ctx, bareEvent(lost, domain.EntitySetting)); err != nil {
			return err
		}
		return errBoom
	})
	if next := appendEvent(t, s, bareEvent("b", domain.EntitySetting)); next != first+1 {
		t.Errorf("after a rolled-back event the next seq is %d, want %d", next, first+1)
	}
	for _, e := range allEvents(t, s, ops.EventQuery{}) {
		if e.Action == lost {
			t.Error("a rolled-back event was kept")
		}
	}
}

func eventsFiltered(t *testing.T, s Subject) {
	one, two := newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{})
	insertTask(t, s, one)
	insertTask(t, s, two)
	appendEvent(t, s, fullEvent(one))                                 // 1
	appendEvent(t, s, fullEvent(two))                                 // 2
	appendEvent(t, s, bareEvent("setting.set", domain.EntitySetting)) // 3
	appendEvent(t, s, fullEvent(one))                                 // 4
	appendEvent(t, s, bareEvent("lane.save", domain.EntityLane))      // 5
	seqs := func(q ops.EventQuery) []int64 {
		var out []int64
		for _, e := range allEvents(t, s, q) {
			out = append(out, e.Seq)
		}
		return out
	}
	action, entity := "setting.set", domain.EntityLane
	cases := map[string]struct {
		q    ops.EventQuery
		want []int64
	}{
		"all":            {ops.EventQuery{}, []int64{1, 2, 3, 4, 5}},
		"after":          {ops.EventQuery{After: 3}, []int64{4, 5}},
		"through":        {ops.EventQuery{Through: 2}, []int64{1, 2}},
		"limit":          {ops.EventQuery{After: 1, Limit: 2}, []int64{2, 3}},
		"task":           {ops.EventQuery{TaskID: &one.ID}, []int64{1, 4}},
		"action":         {ops.EventQuery{Action: &action}, []int64{3}},
		"entity":         {ops.EventQuery{Entity: &entity}, []int64{5}},
		"task and after": {ops.EventQuery{TaskID: &one.ID, After: 1}, []int64{4}},
		"none":           {ops.EventQuery{After: 5}, nil},
	}
	for name, c := range cases {
		if got := seqs(c.q); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: seqs %v, want %v", name, got, c.want)
		}
	}
}

// moveEvent is task's event moving from from (nil: filed) to to at when.
func moveEvent(task domain.Task, from *domain.Status, to domain.Status, when time.Time) domain.Event {
	e := fullEvent(task)
	e.ID, e.OccurredAt, e.FromStatus, e.ToStatus = uuid.Must(uuid.NewV7()), when, from, &to
	return e
}

func statusMoves(t *testing.T, s Subject) {
	group := newTask(t, 1, domain.Input{"type": "group"})
	parent, child, leaf, gone := newTask(t, 2, domain.Input{}), newTask(t, 3, domain.Input{}), newTask(t, 4, domain.Input{}), newTask(t, 5, domain.Input{})
	child.ParentID = &parent.ID
	deleted := at
	gone.DeletedAt = &deleted
	for _, tk := range []domain.Task{group, parent, child, leaf, gone} {
		insertTask(t, s, tk)
	}
	inbox, ready := domain.StatusInbox, domain.StatusReady
	h := func(n int) time.Time { return at.Add(time.Duration(n) * time.Hour) }
	for _, e := range []domain.Event{
		moveEvent(leaf, nil, inbox, h(0)), moveEvent(child, nil, inbox, h(0)), moveEvent(group, nil, inbox, h(0)),
		moveEvent(parent, nil, inbox, h(0)), moveEvent(gone, nil, inbox, h(0)), bareEvent("setting.set", domain.EntitySetting),
		moveEvent(leaf, &inbox, ready, h(5)), moveEvent(child, &inbox, ready, h(1)), moveEvent(gone, &inbox, ready, h(5)),
	} {
		appendEvent(t, s, e)
	}
	got := func(q ops.MoveQuery) map[uuid.UUID]ops.TaskMoves {
		ms, err := s.Events.StatusMoves(context.Background(), q)
		if err != nil {
			t.Fatalf("StatusMoves: %v", err)
		}
		out := map[uuid.UUID]ops.TaskMoves{}
		for _, m := range ms {
			out[m.Task] = m
		}
		return out
	}
	checkMoves(t, got(ops.MoveQuery{}), moveFamily{group, parent, child, leaf, gone, h(5)})
	if since := got(ops.MoveQuery{ExitedSince: h(2)}); len(since) != 1 || since[leaf.ID].Task != leaf.ID || len(since[leaf.ID].Moves) != 2 {
		t.Errorf("exited since +2h: %+v; want the leaf with both its moves", since)
	}
	if some := got(ops.MoveQuery{Tasks: []uuid.UUID{child.ID, gone.ID}}); len(some) != 1 || some[child.ID].Task != child.ID {
		t.Errorf("tasks: %+v; want the child only", some)
	}
	if none := got(ops.MoveQuery{Tasks: []uuid.UUID{}}); len(none) != 0 {
		t.Errorf("no tasks named: %+v; want none", none)
	}
}

// moveFamily is statusMoves's tasks and when the leaf went ready.
type moveFamily struct {
	group, parent, child, leaf, gone domain.Task
	readyAt                          time.Time
}

// checkMoves checks the moves of every live task: the deleted one left out, the leaf filed then
// ready at readyAt, the group and the task with a child marked parents.
func checkMoves(t *testing.T, all map[uuid.UUID]ops.TaskMoves, f moveFamily) {
	t.Helper()
	group, parent, child, leaf, gone, readyAt, ready := f.group, f.parent, f.child, f.leaf, f.gone, f.readyAt, domain.StatusReady
	if len(all) != 4 || all[gone.ID].Task == gone.ID {
		t.Errorf("all: %d tasks %+v; want the 4 live ones", len(all), all)
	}
	if m := all[leaf.ID]; m.Parent || len(m.Moves) != 2 || m.Moves[0].From != domain.StatusNew || m.Moves[1].To != ready || !m.Moves[1].At.Equal(readyAt) {
		t.Errorf("leaf: %+v; want filed then ready at +5h", m)
	}
	if !all[group.ID].Parent || !all[parent.ID].Parent || all[child.ID].Parent {
		t.Errorf("parents: group %v, parent %v, child %v; want true, true, false", all[group.ID].Parent, all[parent.ID].Parent, all[child.ID].Parent)
	}
}
