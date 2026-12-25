package storetest

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The core's cases run the operations of W2-11 through the pipeline over the subject's ports,
// so TS-1's rules (one event per change, none for a refusal or a replay, all or nothing) hold
// on each store, not only on the memory store the core's own tests use.
const ref1 = "r-1"

var coreCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"CoreCreateWritesOneEventAndSignalsIt", coreCreate},
	{"CoreGetFindsATaskByIDOrKey", coreGet},
	{"CoreCountCountsCommittedTasks", coreCount},
	{"CoreRefusalWritesNothing", coreRefusal},
	{"CoreReplayWritesNothing", coreReplay},
	{"CoreFailedCallLeavesNothing", coreFailure},
	{"CoreEventListPagesInSeqOrder", coreEventPages},
}

// rig is a core over a subject, with a clock the case moves and the signals it was given.
type rig struct {
	core    *ops.Core
	clock   *clock
	signals *recorder
	caller  domain.Caller
}

func newRig(t *testing.T, s Subject, change ...func(*ops.Ports)) rig {
	t.Helper()
	r := rig{clock: &clock{now: at}, signals: &recorder{}, caller: domain.Caller{ActorID: user, Surface: domain.SurfaceAPI, RequestID: "req"}}
	ports := ops.Ports{
		Clock: r.clock, IDs: ids{}, Unit: s.Unit, Signals: r.signals, Tasks: s.Tasks, Actors: s.Actors, Lanes: s.Lanes,
		Tags: s.Tags, Attachments: s.Attachments, Links: s.Links, Comments: s.Comments, Attempts: s.Attempts, Questions: s.Questions, Queue: s.Queue, Events: s.Events, Idempotency: s.Idempotency, Settings: s.Settings,
		Credentials: s.Credentials, Views: s.Views, Runs: s.Runs, Passkeys: s.Passkeys, Secrets: secrets{}, Blobs: s.Blobs, Media: ops.MediaTypeFunc(func([]byte) string { return "application/octet-stream" }),
	}
	filer := worker("filer")
	filer.ID, filer.Capabilities = user, []domain.Capability{domain.CapRead, domain.CapProduce}
	if err := putActor(t, s, filer); err != nil {
		t.Fatalf("put the rig's actor: %v", err)
	}
	for _, c := range change {
		c(&ports)
	}
	core, err := ops.New(ports)
	if err != nil {
		t.Fatal(err)
	}
	r.core = core
	return r
}

func (r rig) create(t *testing.T, key string, in domain.Input) (domain.Task, error) {
	t.Helper()
	c := r.caller
	c.IdempotencyKey = key
	return r.core.CreateTask(context.Background(), c, ops.TaskInput{Fields: in})
}

func (r rig) events(t *testing.T, f ops.EventFilter) ops.EventPage {
	t.Helper()
	page, err := r.core.ListEvents(context.Background(), r.caller, f)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	return page
}

func coreCreate(t *testing.T, s Subject) {
	r := newRig(t, s)
	task, err := r.create(t, "k1", domain.Input{fTitle: "Build it", fTags: []string{"store"}})
	if err != nil {
		t.Fatal(err)
	}
	page := r.events(t, ops.EventFilter{})
	if len(page.Events) != 1 || page.HighWaterSeq != 1 {
		t.Fatalf("%d events, high water %d; want one event", len(page.Events), page.HighWaterSeq)
	}
	e := page.Events[0]
	checkCreateEvent(t, e, task)
	stored, err := r.core.GetTask(context.Background(), r.caller, task.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	sameTask(t, stored, task)
	if stored.LastEventSeq != e.Seq || stored.Key != task.Key {
		t.Errorf("stored task: seq %d key %q; answered %d %q", stored.LastEventSeq, stored.Key, e.Seq, task.Key)
	}
	if got := r.signals.batches(); len(got) != 1 || !reflect.DeepEqual(got[0], []ops.Signal{ops.SignalOf(e)}) {
		t.Errorf("signals %+v, want the event's one signal", got)
	}
	history, err := r.core.TaskHistory(context.Background(), r.caller, task.Key, ops.Page{})
	if err != nil || len(history.Events) != 1 || history.Events[0].Seq != e.Seq {
		t.Errorf("history: %+v, %v", history, err)
	}
}

// checkCreateEvent: the event of task.create names the call, the task and its new status.
func checkCreateEvent(t *testing.T, e domain.Event, task domain.Task) {
	t.Helper()
	if e.Action != ops.OpTaskCreate || e.Entity != domain.EntityTask || e.EntityID != task.ID {
		t.Errorf("event names %s %s %s", e.Action, e.Entity, e.EntityID)
	}
	if e.Actor != user || e.Surface != domain.SurfaceAPI || *e.RequestID != "req" || *e.IdempotencyKey != "k1" {
		t.Errorf("event caller fields %v %s %v %v", e.Actor, e.Surface, e.RequestID, e.IdempotencyKey)
	}
	checkCreateEventTask(t, e, task)
}

// checkCreateEventTask: the event carries the task's version and seq, and the fields it set.
func checkCreateEventTask(t *testing.T, e domain.Event, task domain.Task) {
	t.Helper()
	if *e.TaskID != task.ID || *e.TaskVersion != 1 || e.FromStatus != nil || *e.ToStatus != domain.StatusInbox {
		t.Errorf("event task fields %v %v %v %v", e.TaskID, e.TaskVersion, e.FromStatus, e.ToStatus)
	}
	if !e.OccurredAt.Equal(task.CreatedAt) || task.LastEventSeq != e.Seq || task.Version != 1 {
		t.Errorf("task %v seq %d version %d, event at %v seq %d", task.CreatedAt, task.LastEventSeq, task.Version, e.OccurredAt, e.Seq)
	}
	if !slices.ContainsFunc(e.Changes, func(c domain.Change) bool { return c.Field == fTitle && string(c.Before) == "null" }) {
		t.Errorf("the event does not record the title: %+v", e.Changes)
	}
}

func coreGet(t *testing.T, s Subject) {
	r := newRig(t, s)
	task, err := r.create(t, "", domain.Input{fTitle: "One"})
	if err != nil {
		t.Fatal(err)
	}
	if task.Key != domain.TaskKey(domain.DefaultKeyPrefix, task.Number) {
		t.Errorf("key %q under the default prefix", task.Key)
	}
	for _, ref := range []string{task.ID.String(), task.Key} {
		got, getErr := r.core.GetTask(context.Background(), r.caller, ref)
		if getErr != nil || got.ID != task.ID || got.Key != task.Key {
			t.Errorf("GetTask(%s): %v %q, %v", ref, got.ID, got.Key, getErr)
		}
	}
	err = s.Unit.Do(context.Background(), func(ctx context.Context) error {
		return s.Settings.PutSetting(ctx, domain.SettingKeyPrefix, []byte(`"OPS"`), at)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.core.GetTask(context.Background(), r.caller, "ops-"+task.Key[4:]); err != nil || got.Key != "OPS-"+task.Key[4:] {
		t.Errorf("after the prefix changed: %q, %v", got.Key, err)
	}
	for _, ref := range []string{task.Key, uuid.NewString(), "OPS-999", "nonsense"} {
		_, err := r.core.GetTask(context.Background(), r.caller, ref)
		if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeNotFound {
			t.Errorf("GetTask(%s): want not_found, got %v", ref, err)
		}
	}
}

// coreRefusal: a refused call writes no event and changes nothing (S-05 criteria 1 and 4).
func coreRefusal(t *testing.T, s Subject) {
	r := newRig(t, s)
	if _, err := r.create(t, "", domain.Input{fTitle: "First", fExternalRef: "x"}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]domain.Input{
		"duplicate external_ref": {fTitle: "Second", fExternalRef: "x"},
		"no title":               {fPriority: "high"},
		"a field of Ergon's":     {fTitle: "Third", fStatus: "ready"},
	} {
		if _, err := r.create(t, "", in); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
	if page := r.events(t, ops.EventFilter{}); len(page.Events) != 1 || page.HighWaterSeq != 1 {
		t.Errorf("refusals wrote events: %d, high water %d", len(page.Events), page.HighWaterSeq)
	}
	if got := r.signals.batches(); len(got) != 1 {
		t.Errorf("refusals sent signals: %d batches", len(got))
	}
}

// coreReplay: the same key with the same call answers as the first time and writes nothing
// (S-05 criterion 2); with another call it is refused (OP-4); a refusal is final for its key.
func coreReplay(t *testing.T, s Subject) {
	r := newRig(t, s)
	in := domain.Input{fTitle: "Once", fExternalRef: ref1}
	first, err := r.create(t, "same", in)
	if err != nil {
		t.Fatal(err)
	}
	r.clock.advance(time.Hour)
	again, err := r.create(t, "same", in)
	if err != nil || again.ID != first.ID || again.LastEventSeq != first.LastEventSeq {
		t.Fatalf("replay: %v %d, %v; want task %v seq %d", again.ID, again.LastEventSeq, err, first.ID, first.LastEventSeq)
	}
	sameTask(t, again, first)
	_, err = r.create(t, "same", domain.Input{fTitle: "Other"})
	if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeIdempotencyConflict {
		t.Errorf("another call with the key: want idempotency_conflict, got %v", err)
	}
	_, err = r.create(t, "dup", domain.Input{fTitle: "Dup", fExternalRef: ref1})
	if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeDuplicate {
		t.Fatalf("want duplicate, got %v", err)
	}
	_, err = r.create(t, "dup", domain.Input{fTitle: "Dup", fExternalRef: ref1})
	if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeDuplicate || rf.Detail == "" {
		t.Errorf("the refusal replayed: want duplicate with its detail, got %v", err)
	}
	if page := r.events(t, ops.EventFilter{}); len(page.Events) != 1 {
		t.Errorf("replays wrote events: %d", len(page.Events))
	}
	if got := r.signals.batches(); len(got) != 1 {
		t.Errorf("replays sent signals: %d batches", len(got))
	}
}

// failingEvents fails every append, after the task row is written: the unit must roll back.
type failingEvents struct{ ops.EventStore }

var errAppend = errors.New("storetest: the event could not be written")

func (failingEvents) AppendEvent(context.Context, domain.Event) (int64, error) { return 0, errAppend }

// coreFailure: a call that fails after it wrote rows leaves nothing it touched changed and no
// event (S-05 criterion 4, OP-3), and its key is not spent.
func coreFailure(t *testing.T, s Subject) {
	broken := newRig(t, s, func(p *ops.Ports) { p.Events = failingEvents{s.Events} })
	_, err := broken.create(t, "k", domain.Input{fTitle: "Lost", fExternalRef: lost, fTags: []string{"t"}})
	if !errors.Is(err, errAppend) {
		t.Fatalf("want the store's error, got %v", err)
	}
	if _, lookupErr := s.Tasks.TaskIDByExternalRef(context.Background(), lost); !errors.Is(lookupErr, ops.ErrNotFound) {
		t.Errorf("the failed call's task was kept: %v", lookupErr)
	}
	if high, _ := s.Events.HighWaterSeq(context.Background()); high != 0 {
		t.Errorf("high water %d after a failed call", high)
	}
	if got := broken.signals.batches(); len(got) != 0 {
		t.Errorf("a failed call sent signals: %+v", got)
	}
	r := newRig(t, s)
	task, err := r.create(t, "k", domain.Input{fTitle: "Lost", fExternalRef: lost, fTags: []string{"t"}})
	if err != nil || task.LastEventSeq != 1 {
		t.Errorf("the same call again: seq %d, %v", task.LastEventSeq, err)
	}
}

// coreEventPages: a page holds at most its limit and says when more follow; asking again from
// the last seq returned gets the rest, in order, with none missing (S-12 criterion 3).
func coreEventPages(t *testing.T, s Subject) {
	r := newRig(t, s)
	for range 5 {
		if _, err := r.create(t, "", domain.Input{fTitle: "T"}); err != nil {
			t.Fatal(err)
		}
	}
	var seen []int64
	for after := int64(0); ; {
		page := r.events(t, ops.EventFilter{After: after, Limit: 2})
		if page.HighWaterSeq != 5 || len(page.Events) > 2 {
			t.Fatalf("page after %d: %d events, high water %d", after, len(page.Events), page.HighWaterSeq)
		}
		for _, e := range page.Events {
			seen = append(seen, e.Seq)
			after = e.Seq
		}
		if !page.More {
			break
		}
	}
	if !slices.Equal(seen, []int64{1, 2, 3, 4, 5}) {
		t.Errorf("paged seqs %v, want 1 to 5", seen)
	}
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type ids struct{}

func (ids) New() uuid.UUID { return uuid.Must(uuid.NewV7()) }

type secrets struct{}

// Random is two new ids: unique, which is all a secret's bytes need to be in the suite.
func (secrets) Random() [32]byte {
	a, b := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	return [32]byte(append(a[:], b[:]...))
}

type recorder struct {
	mu  sync.Mutex
	all [][]ops.Signal
}

func (r *recorder) Committed(_ context.Context, signals []ops.Signal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.all = append(r.all, signals)
}

func (r *recorder) batches() [][]ops.Signal {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.all)
}

func coreCount(t *testing.T, s Subject) {
	r := newRig(t, s)
	count := func() int {
		t.Helper()
		n, err := r.core.CountTasks(context.Background(), r.caller)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(); n != 0 {
		t.Fatalf("an empty store counts %d tasks", n)
	}
	for _, title := range []string{"One", "Two"} {
		if _, err := r.create(t, "", domain.Input{fTitle: title}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.create(t, "", domain.Input{}); err == nil {
		t.Fatal("a task with no title was filed")
	}
	if n := count(); n != 2 {
		t.Errorf("want 2 tasks (a refused one is not counted), got %d", n)
	}
	byStatus, err := r.core.CountTasksByStatus(context.Background(), r.caller)
	if err != nil {
		t.Fatal(err)
	}
	if len(byStatus) != 9 || byStatus[domain.StatusInbox] != 2 || byStatus[domain.StatusReady] != 0 {
		t.Errorf("by status: want every status, inbox 2 and the rest 0, got %v", byStatus)
	}
}
