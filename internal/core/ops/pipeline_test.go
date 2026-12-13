package ops_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

var filer = domain.Caller{ActorID: harness.CountingID(900), Surface: domain.SurfaceMCP, RequestID: "r1"}

func highWater(t *testing.T, h harness.Core) int64 {
	t.Helper()
	n, err := h.Store.HighWaterSeq(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func newTask(t *testing.T) domain.Task {
	t.Helper()
	task, err := domain.NewTask(domain.Filing{ID: harness.CountingID(50), Number: 1, By: filer.ActorID}, domain.Input{"title": "x"}, domain.WriterProducer, harness.Epoch)
	if err != nil {
		t.Fatal(err)
	}
	task.Ordinal = domain.OrdinalAfter("")
	return task
}

// TestEventsAreWrittenLastAndSignalledAfterTheCommit: the pipeline gives each event the
// caller's fields, the run's time and the next seq, the task takes that seq, and the signal of
// each committed event is sent once (4.5, E-8).
func TestEventsAreWrittenLastAndSignalledAfterTheCommit(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	task := newTask(t)
	got, err := ops.Record(ctx, h.Core, filer, domain.Event{Action: "task.create", Entity: domain.EntityTask, EntityID: task.ID}, &task)
	if err != nil || got.LastEventSeq != 1 {
		t.Fatalf("Record: %+v, %v", got, err)
	}
	if _, recErr := ops.Record(ctx, h.Core, filer, domain.Event{Action: "setting.set", Entity: "setting", EntityID: harness.CountingID(51)}, nil); recErr != nil {
		t.Fatal(recErr)
	}
	events, err := h.Store.Events(ctx, ops.EventQuery{Through: highWater(t, h), Limit: 10})
	if err != nil || len(events) != 2 {
		t.Fatalf("events %+v, %v", events, err)
	}
	checkRecorded(t, h, events, task)
	stored, err := h.Store.Task(ctx, task.ID)
	if err != nil || stored.LastEventSeq != 1 {
		t.Errorf("the task's last_event_seq: %d, %v", stored.LastEventSeq, err)
	}
	want := [][]ops.Signal{{ops.SignalOf(events[0])}, {ops.SignalOf(events[1])}}
	if b := h.Signals.Batches(); !reflect.DeepEqual(b, want) {
		t.Errorf("signals: got %v, want %v", b, want)
	}
}

// TestAWriteThatChangesNothingWritesNoEvent: a body with no effects writes no event and sends
// no signal (E-2, S-05 criterion 2), yet its answer is kept for its key and replayed.
func TestAWriteThatChangesNothingWritesNoEvent(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	c := filer
	c.IdempotencyKey = "nothing"
	for range 2 {
		if n, err := ops.NoChange(ctx, h.Core, c, 7); err != nil || n != 7 {
			t.Fatalf("NoChange: %d, %v", n, err)
		}
	}
	_, err := ops.NoChange(ctx, h.Core, c, 8)
	refused(t, err, domain.CodeIdempotencyConflict)
	if _, err := h.Store.IdempotencyRecord(ctx, filer.ActorID, "nothing"); err != nil {
		t.Errorf("the answer was not kept for its key: %v", err)
	}
	if n := highWater(t, h); n != 0 {
		t.Errorf("a write that changed nothing wrote %d events", n)
	}
	if b := h.Signals.Batches(); len(b) != 0 {
		t.Errorf("a write that changed nothing sent signals: %v", b)
	}
}

// checkRecorded checks the two events of TestEventsAreWrittenLastAndSignalledAfterTheCommit.
func checkRecorded(t *testing.T, h harness.Core, events []domain.Event, task domain.Task) {
	t.Helper()
	e := events[0]
	if e.Seq != 1 || e.Actor != filer.ActorID || e.Surface != filer.Surface || !e.OccurredAt.Equal(h.Clock.Now()) {
		t.Errorf("event: %+v", e)
	}
	if *e.RequestID != "r1" || e.IdempotencyKey != nil || *e.TaskID != task.ID || *e.TaskVersion != 1 {
		t.Errorf("event: %+v", e)
	}
	if e := events[1]; e.Seq != 2 || e.TaskID != nil || e.TaskVersion != nil {
		t.Errorf("an event about no task: %+v", e)
	}
}

var errAppend = errors.New("ops_test: the event could not be written")

// failingEvents is an event store that cannot append.
type failingEvents struct{ ops.EventStore }

func (failingEvents) AppendEvent(context.Context, domain.Event) (int64, error) { return 0, errAppend }

// TestAnEventThatCannotBeWrittenRollsTheUnitBack: the event is part of the unit; when it fails,
// the row the body wrote is gone and nothing is signalled.
func TestAnEventThatCannotBeWrittenRollsTheUnitBack(t *testing.T) {
	h := harness.NewCore(t, func(p *ops.Ports) { p.Events = failingEvents{p.Events} })
	task := newTask(t)
	_, err := ops.Record(context.Background(), h.Core, filer, domain.Event{Action: "task.create", Entity: domain.EntityTask, EntityID: task.ID}, &task)
	if !errors.Is(err, errAppend) {
		t.Fatalf("want the append's error, got %v", err)
	}
	if _, err := h.Store.Task(context.Background(), task.ID); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("the task survived its failed event: %v", err)
	}
	if b := h.Signals.Batches(); len(b) != 0 {
		t.Errorf("a failed unit sent signals: %v", b)
	}
}
