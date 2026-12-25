package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The field names and values the cases use more than once.
const (
	fTitle       = "title"
	fTags        = "tags"
	fExternalRef = "external_ref"
	fPriority    = "priority"
	fStatus      = "status"
	lost         = "lost"
)

var taskCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"TaskRoundTripsEveryField", taskRoundTrip},
	{"TaskNullFieldsReadBackNull", taskNulls},
	{"TaskTakesEveryEnumValue", taskEveryEnumValue},
	{"TaskMissingIsNotFound", taskMissing},
	{"TaskNumberAndExternalRefFindTheTask", taskLookups},
	{"TaskDuplicateNumberOrExternalRefIsRefused", taskDuplicates},
	{"TaskNumberIsNeverHandedOutTwice", taskNumbers},
	{"TaskLastOrdinalIsTheGreatestOfTheBandByteByByte", taskLastOrdinal},
	{"TaskOrdinalNextIsTheNeighbourInTheBand", taskOrdinalNext},
	{"TaskRollsBackWithItsUnit", taskRollsBack},
	{"TaskUpdateWritesEveryFieldAndReplacesTheTags", taskUpdate},
	{"TaskUpdateOfAMissingTaskIsNotFound", taskUpdateMissing},
	{"TaskUpdateRefusesAnotherTasksExternalRef", taskUpdateDuplicate},
	{"SettingRoundTripsAndIsReplaced", settingRoundTrip},
	{"SettingsAreListedByKeyWithTheirTime", settingsList},
	{"IdempotencyRecordRoundTripsAndIsReplaced", idempotencyRoundTrip},
	{"IdempotencyRecordsAreDeletedOldestFirstUpToATime", idempotencyDelete},
}

var (
	at   = time.Date(2026, 12, 12, 10, 11, 12, 345678000, time.UTC) //nolint:gochecknoglobals // a fixed test time; time.Time cannot be a const
	user = uuid.MustParse("00000000-0000-7000-8000-0000000000aa")   //nolint:gochecknoglobals // a fixed actor id; a UUID cannot be a const
)

// newTask is a valid task with every nullable field null, as NewTask files it.
func newTask(t *testing.T, number int64, in domain.Input) domain.Task {
	t.Helper()
	if _, ok := in["title"]; !ok {
		in["title"] = "A task"
	}
	task, err := domain.NewTask(domain.Filing{ID: uuid.Must(uuid.NewV7()), Number: number, By: user}, in, domain.WriterProducer, at)
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	task.Ordinal = domain.OrdinalAfter("")
	return task
}

// fullTask is a task with a value in every field, the parent named, for the round trip.
func fullTask(t *testing.T, number int64, parent uuid.UUID) domain.Task {
	t.Helper()
	task := newTask(t, number, domain.Input{fTitle: "Every field ünïcödé 日本 🙂"})
	text := func(s string) *string { return &s }
	n := func(v int64) *int64 { return &v }
	id := func() *uuid.UUID { v := uuid.Must(uuid.NewV7()); return &v }
	when := func(d time.Duration) *time.Time { v := at.Add(d); return &v }
	yes := true
	task.Description, task.ExternalRef = text("# Markdown\n\nwith \"quotes\" and \\ back"), text("ext-"+uuid.NewString())
	task.SourceKind, task.SourceRef, task.SourceURL = new(domain.SourceAgentSession), text("session 9"), text("https://example.invalid/x")
	task.OwnerWords, task.Project, task.Repo, task.Area = text("the owner's words"), text("ergon"), text("zbmowrey/ergon"), text("store")
	task.Tags = []string{"a-b", "c_d", "e.f:g/h", "z"}
	task.Status, task.StatusReason, task.StatusNote = domain.StatusBlocked, new(domain.ReasonManual), text("waiting")
	task.BlockedOn, task.ResumeStatus, task.Resolution = text("the owner"), new(domain.StatusReady), new(domain.ResolutionObsolete)
	task.Priority, task.Ordinal, task.Version = domain.PriorityUrgent, "b1z~", 41
	task.Effort, task.Impact, task.Confidence, task.Risk = n(1), n(5), n(3), new(domain.RiskHigh)
	task.Reversible, task.ExpectedMinutes = &yes, n(90)
	task.Lane, task.ReasoningEffort, task.AgentKind = text("opus"), new(domain.EffortXHigh), text("claude")
	task.RequiresApproval, task.ApprovedAt, task.ApprovedBy, task.ReviewRequired = true, when(time.Minute), id(), true
	task.Goal, task.Scope, task.AllowedChanges = text("goal"), text("scope"), text("allowed")
	task.Verification, task.Prohibited, task.DataHandling = text("verify"), text("not this"), text("private")
	task.KnownContext, task.Deliverable, task.Escalation = text("context"), text("a PR"), text("ask")
	task.ParentID, task.CurrentAttemptID, task.AttemptCount, task.ResultAttemptID = &parent, id(), 7, id()
	task.LastEventSeq = 12
	task.UpdatedAt, task.LastActivityAt, task.StatusChangedAt = at.Add(time.Hour), at.Add(2*time.Hour), at.Add(3*time.Hour)
	task.FirstReadyAt, task.ReadyAt, task.FirstClaimedAt = when(4*time.Hour), when(5*time.Hour), when(6*time.Hour)
	task.FirstStartedAt, task.ClosedAt, task.DueAt = when(7*time.Hour), when(8*time.Hour), when(9*time.Hour)
	task.NotBefore, task.DeletedAt = when(10*time.Hour), when(11*time.Hour)
	task.Custom = json.RawMessage(`{"nested":{"list":[1,2.5,"three",null,true]},"text":"ü\n"}`)
	return task
}

func insertTask(t *testing.T, s Subject, task domain.Task) {
	t.Helper()
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Tasks.InsertTask(ctx, task) })
	if err != nil {
		t.Fatalf("InsertTask: %v", err)
	}
}

func getTask(t *testing.T, s Subject, id uuid.UUID) domain.Task {
	t.Helper()
	task, err := s.Tasks.Task(context.Background(), id)
	if err != nil {
		t.Fatalf("Task(%s): %v", id, err)
	}
	return task
}

// sameTask compares every field of the field table but the key, which no store keeps. JSON
// is compared by meaning and times as instants in UTC.
func sameTask(t *testing.T, got, want domain.Task) {
	t.Helper()
	for _, f := range domain.TaskFields() {
		g, w := f.Get(&got), f.Get(&want)
		switch wv := w.(type) {
		case json.RawMessage:
			var gj, wj any
			gr, _ := g.(json.RawMessage)
			_ = json.Unmarshal(gr, &gj)
			_ = json.Unmarshal(wv, &wj)
			if !reflect.DeepEqual(gj, wj) {
				t.Errorf("%s: got %s, want %s", f.Name, g, wv)
			}
		case time.Time:
			if gt, ok := g.(time.Time); !ok || !gt.Equal(wv) || gt.Location() != time.UTC {
				t.Errorf("%s: got %v, want %v in UTC", f.Name, g, wv)
			}
		default:
			if f.Name != "key" && !reflect.DeepEqual(g, w) {
				t.Errorf("%s: got %#v, want %#v", f.Name, g, w)
			}
		}
	}
}

func updateTask(s Subject, task domain.Task) error {
	return s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Tasks.UpdateTask(ctx, task) })
}

// taskUpdate writes a value in every field over a task with none, then every field back to null.
func taskUpdate(t *testing.T, s Subject) {
	parent := newTask(t, 1, domain.Input{})
	insertTask(t, s, parent)
	plain := newTask(t, 2, domain.Input{fTags: []string{"old", "z"}})
	insertTask(t, s, plain)
	full := fullTask(t, 2, parent.ID)
	full.ID = plain.ID
	for _, want := range []domain.Task{full, newTask(t, 2, domain.Input{})} {
		want.ID = plain.ID
		if err := updateTask(s, want); err != nil {
			t.Fatalf("UpdateTask: %v", err)
		}
		var got domain.Task
		err := s.Unit.Do(context.Background(), func(ctx context.Context) (err error) {
			got, err = s.Tasks.TaskForUpdate(ctx, want.ID)
			return err
		})
		if err != nil {
			t.Fatalf("TaskForUpdate: %v", err)
		}
		sameTask(t, got, want)
		err = s.Unit.Do(context.Background(), func(ctx context.Context) (err error) {
			got, err = s.Tasks.ParentTask(ctx, want.ID)
			return errors.Join(err, s.Tasks.LockTaskKey(ctx, want.ID))
		})
		if err != nil {
			t.Fatalf("ParentTask, LockTaskKey: %v", err)
		}
		sameTask(t, got, want)
	}
}

func taskUpdateMissing(t *testing.T, s Subject) {
	task := newTask(t, 1, domain.Input{})
	if err := updateTask(s, task); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("UpdateTask of a task never inserted: %v, want ops.ErrNotFound", err)
	}
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		_, err := s.Tasks.TaskForUpdate(ctx, task.ID)
		return err
	})
	if !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("TaskForUpdate of a task never inserted: %v, want ops.ErrNotFound", err)
	}
}

func taskUpdateDuplicate(t *testing.T, s Subject) {
	first := newTask(t, 1, domain.Input{fExternalRef: "ext-taken"})
	insertTask(t, s, first)
	second := newTask(t, 2, domain.Input{})
	insertTask(t, s, second)
	second.ExternalRef = first.ExternalRef
	if err := updateTask(s, second); err == nil {
		t.Fatal("UpdateTask gave a second task the first one's external_ref")
	}
	sameTask(t, getTask(t, s, second.ID), newTaskLike(second))
}

// newTaskLike is task as it was inserted, before the refused change of its external_ref.
func newTaskLike(task domain.Task) domain.Task {
	task.ExternalRef = nil
	return task
}

func taskRoundTrip(t *testing.T, s Subject) {
	parent := newTask(t, 1, domain.Input{})
	insertTask(t, s, parent)
	want := fullTask(t, 2, parent.ID)
	insertTask(t, s, want)
	got := getTask(t, s, want.ID)
	sameTask(t, got, want)
	if got.Key != "" {
		t.Errorf("the store made a key %q; keys are derived by the core", got.Key)
	}
}

func taskNulls(t *testing.T, s Subject) {
	want := newTask(t, 1, domain.Input{})
	insertTask(t, s, want)
	got := getTask(t, s, want.ID)
	sameTask(t, got, want)
	if got.Tags == nil {
		t.Error("tags: an empty set read back as nil")
	}
}

// taskEveryEnumValue stores each value of each enum field once: the store's checks and the
// domain's enums cannot drift apart unnoticed.
func taskEveryEnumValue(t *testing.T, s Subject) {
	number := int64(0)
	for _, f := range domain.TaskFields() {
		if f.Kind != domain.KindEnum {
			continue
		}
		e, _ := domain.EnumNamed(f.Of)
		for _, v := range e.Values {
			number++
			task := newTask(t, number, domain.Input{})
			if err := f.Set(&task, v); err != nil {
				t.Fatalf("%s = %s: %v", f.Name, v, err)
			}
			insertTask(t, s, task)
			if got := f.Get(new(getTask(t, s, task.ID))); got != v {
				t.Errorf("%s: wrote %q, read %v", f.Name, v, got)
			}
		}
	}
}

func taskMissing(t *testing.T, s Subject) {
	ctx := context.Background()
	if _, err := s.Tasks.Task(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("Task: want ops.ErrNotFound, got %v", err)
	}
	if _, err := s.Tasks.TaskIDByNumber(ctx, 99); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("TaskIDByNumber: want ops.ErrNotFound, got %v", err)
	}
	if _, err := s.Tasks.TaskIDByExternalRef(ctx, "nothing"); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("TaskIDByExternalRef: want ops.ErrNotFound, got %v", err)
	}
}

func taskLookups(t *testing.T, s Subject) {
	task := newTask(t, 5, domain.Input{fExternalRef: "jira:ERG-5"})
	insertTask(t, s, task)
	insertTask(t, s, newTask(t, 6, domain.Input{}))
	ctx := context.Background()
	if id, err := s.Tasks.TaskIDByNumber(ctx, 5); err != nil || id != task.ID {
		t.Errorf("TaskIDByNumber(5) = %v, %v", id, err)
	}
	if id, err := s.Tasks.TaskIDByExternalRef(ctx, "jira:ERG-5"); err != nil || id != task.ID {
		t.Errorf("TaskIDByExternalRef = %v, %v", id, err)
	}
}

func taskDuplicates(t *testing.T, s Subject) {
	first := newTask(t, 1, domain.Input{fExternalRef: "x-1"})
	insertTask(t, s, first)
	for name, dup := range map[string]domain.Task{
		"id": first, "number": newTask(t, 1, domain.Input{}), fExternalRef: newTask(t, 2, domain.Input{fExternalRef: "x-1"}),
	} {
		err := s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Tasks.InsertTask(ctx, dup) })
		if err == nil {
			t.Errorf("a second task with the same %s was stored", name)
		}
	}
}

func taskNumbers(t *testing.T, s Subject) {
	ctx := context.Background()
	var first, lost, next int64
	_ = s.Unit.Do(ctx, func(ctx context.Context) (err error) { first, err = s.Tasks.NextTaskNumber(ctx); return err })
	_ = s.Unit.Do(ctx, func(ctx context.Context) error {
		lost, _ = s.Tasks.NextTaskNumber(ctx)
		return errBoom
	})
	_ = s.Unit.Do(ctx, func(ctx context.Context) (err error) { next, err = s.Tasks.NextTaskNumber(ctx); return err })
	if first < 1 || lost <= first || next <= lost {
		t.Errorf("numbers %d, %d (rolled back), %d: each must be above the last, none reused", first, lost, next)
	}
}

func taskLastOrdinal(t *testing.T, s Subject) {
	ctx := context.Background()
	if last, err := s.Tasks.LastOrdinal(ctx, domain.PriorityNormal); err != nil || last != "" {
		t.Fatalf("empty band: %q, %v", last, err)
	}
	for i, o := range []string{"aV", "aa", "aZ", "a_"} {
		task := newTask(t, int64(i+1), domain.Input{})
		task.Ordinal = o
		insertTask(t, s, task)
	}
	urgent := newTask(t, 9, domain.Input{fPriority: "urgent"})
	urgent.Ordinal = "z"
	insertTask(t, s, urgent)
	if last, err := s.Tasks.LastOrdinal(ctx, domain.PriorityNormal); err != nil || last != "aa" {
		t.Errorf("LastOrdinal = %q, %v; want aa (byte order: Z and _ sort before a)", last, err)
	}
}

func taskOrdinalNext(t *testing.T, s Subject) {
	ctx := context.Background()
	ids := map[string]uuid.UUID{}
	for i, o := range []string{"a_", "aX", "aV", "aZ"} { // byte order: aV, aX, aZ, a_
		task := newTask(t, int64(i+1), domain.Input{})
		task.Ordinal, ids[o] = o, task.ID
		insertTask(t, s, task)
	}
	urgent := newTask(t, 9, domain.Input{fPriority: string(domain.PriorityUrgent)})
	urgent.Ordinal = "aW"
	insertTask(t, s, urgent)
	none := uuid.Nil
	cases := []struct {
		of     string
		above  bool
		except uuid.UUID
		want   string
	}{
		{"", true, none, "aV"},
		{"aV", true, none, "aX"},
		{"a_", true, none, ""},
		{"aV", true, ids["aX"], "aZ"},
		{"", false, none, "a_"},
		{"aX", false, none, "aV"},
		{"aV", false, none, ""},
		{"", false, ids["a_"], "aZ"},
	}
	for _, c := range cases {
		if got, err := s.Tasks.OrdinalNext(ctx, domain.PriorityNormal, c.of, c.above, c.except); err != nil || got != c.want {
			t.Errorf("OrdinalNext(%q, above %v) = %q, %v; want %q", c.of, c.above, got, err, c.want)
		}
	}
	if err := s.Unit.Do(ctx, s.Tasks.LockOrder); err != nil {
		t.Errorf("LockOrder: %v", err)
	}
}

func taskRollsBack(t *testing.T, s Subject) {
	task := newTask(t, 1, domain.Input{fTags: []string{"x"}})
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if err := s.Tasks.InsertTask(ctx, task); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("Do: %v", err)
	}
	if _, err := s.Tasks.Task(context.Background(), task.ID); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("a rolled-back task was kept: %v", err)
	}
	insertTask(t, s, task) // its number and tags are free again
}

func settingRoundTrip(t *testing.T, s Subject) {
	ctx := context.Background()
	if _, err := s.Settings.Setting(ctx, domain.SettingKeyPrefix); !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("a setting never set: want ops.ErrNotFound, got %v", err)
	}
	for _, v := range []string{`"ABC"`, `"XY"`} {
		err := s.Unit.Do(ctx, func(ctx context.Context) error {
			return s.Settings.PutSetting(ctx, domain.SettingKeyPrefix, json.RawMessage(v), at)
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.Settings.Setting(ctx, domain.SettingKeyPrefix); err != nil || string(got) != v {
			t.Errorf("Setting = %s, %v; want %s", got, err, v)
		}
	}
}

// settingsList reads back every setting that was set, by key, with its time.
func settingsList(t *testing.T, s Subject) {
	ctx := context.Background()
	before, err := s.Settings.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Unit.Do(ctx, func(ctx context.Context) error {
		if putErr := s.Settings.PutSetting(ctx, "test.list.b", json.RawMessage("2"), at); putErr != nil {
			return putErr
		}
		return s.Settings.PutSetting(ctx, "test.list.a", json.RawMessage(`"x"`), at.Add(time.Second))
	})
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.Settings.Settings(ctx)
	if err != nil || len(all) != len(before)+2 {
		t.Fatalf("Settings = %d rows, %v; want %d", len(all), err, len(before)+2)
	}
	want := []ops.StoredSetting{
		{Key: "test.list.a", Value: json.RawMessage(`"x"`), UpdatedAt: at.Add(time.Second)},
		{Key: "test.list.b", Value: json.RawMessage("2"), UpdatedAt: at},
	}
	got := listedByKey(t, all, "test.list.")
	for i := range want {
		if len(got) != len(want) || got[i].Key != want[i].Key || string(got[i].Value) != string(want[i].Value) || !got[i].UpdatedAt.Equal(want[i].UpdatedAt) {
			t.Fatalf("Settings: %+v; want %+v", got, want)
		}
	}
}

// listedByKey fails when all is not in key order, and returns its rows whose key has prefix.
func listedByKey(t *testing.T, all []ops.StoredSetting, prefix string) []ops.StoredSetting {
	t.Helper()
	var out []ops.StoredSetting
	for i, r := range all {
		if i > 0 && all[i-1].Key >= r.Key {
			t.Errorf("not by key: %s before %s", all[i-1].Key, r.Key)
		}
		if strings.HasPrefix(r.Key, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func idempotencyDelete(t *testing.T, s Subject) {
	ctx := context.Background()
	for i := range 4 { // k0 is the oldest
		r := ops.IdempotencyRecord{Actor: user, Key: fmt.Sprintf("k%d", i), Operation: "task.create", Answer: []byte("{}"), CreatedAt: at.Add(time.Duration(i) * time.Hour)}
		if err := s.Unit.Do(ctx, func(ctx context.Context) error { return s.Idempotency.PutIdempotencyRecord(ctx, r) }); err != nil {
			t.Fatal(err)
		}
	}
	through := at.Add(2 * time.Hour)
	for _, want := range []struct{ deleted, left int }{{2, 2}, {1, 1}, {0, 1}} {
		if n, err := s.Idempotency.DeleteIdempotencyRecords(ctx, through, 2); n != want.deleted || err != nil {
			t.Errorf("deleted %d records, %v; want %d", n, err, want.deleted)
		}
		left := 0
		for i := range 4 {
			_, err := s.Idempotency.IdempotencyRecord(ctx, user, fmt.Sprintf("k%d", i))
			if err == nil {
				left++
			}
			if (err == nil) != (i >= 4-want.left) {
				t.Errorf("k%d with %d left: %v", i, want.left, err)
			}
		}
	}
}

func idempotencyRoundTrip(t *testing.T, s Subject) {
	ctx := context.Background()
	if _, err := s.Idempotency.IdempotencyRecord(ctx, user, "k"); !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("no record: want ops.ErrNotFound, got %v", err)
	}
	for i, answer := range []string{`{"value":{"n":1}}`, `{"refusal":{"code":"duplicate"}}`} {
		want := ops.IdempotencyRecord{
			Actor: user, Key: "k", Operation: "task.create", Answer: []byte(answer), CreatedAt: at.Add(time.Duration(i) * time.Hour),
		}
		want.Fingerprint[0], want.Fingerprint[31] = byte(i), 0xff
		err := s.Unit.Do(ctx, func(ctx context.Context) error {
			locked, err := s.Idempotency.TryLockIdempotencyKey(ctx, user, "k")
			if err != nil || !locked {
				t.Errorf("TryLockIdempotencyKey with no other unit: %v %v", locked, err)
			}
			return s.Idempotency.PutIdempotencyRecord(ctx, want)
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Idempotency.IdempotencyRecord(ctx, user, "k")
		var gj, wj any
		_ = json.Unmarshal(got.Answer, &gj)
		_ = json.Unmarshal(want.Answer, &wj)
		if err != nil || got.Fingerprint != want.Fingerprint || got.Operation != want.Operation ||
			!got.CreatedAt.Equal(want.CreatedAt) || !reflect.DeepEqual(gj, wj) {
			t.Errorf("record %d: got %+v, %v; want %+v", i, got, err, want)
		}
	}
	if _, err := s.Idempotency.IdempotencyRecord(ctx, uuid.Must(uuid.NewV7()), "k"); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("another actor's key is its own (IK-3): %v", err)
	}
}
