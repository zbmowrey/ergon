package ops_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func create(t *testing.T, h harness.Core, key string, in domain.Input) (domain.Task, error) {
	t.Helper()
	c := filer
	c.IdempotencyKey = key
	return h.CreateTask(context.Background(), c, ops.TaskInput{Fields: in})
}

func refused(t *testing.T, err error, code domain.Code) {
	t.Helper()
	if r, ok := domain.RefusalOf(err); !ok || r.Code != code {
		t.Fatalf("want refusal %s, got %v", code, err)
	}
}

func isRefusal(err error) bool {
	_, ok := domain.RefusalOf(err)
	return ok
}

func TestCreateTaskAnswersWithKeyVersionAndSeq(t *testing.T) {
	h := harness.NewCore(t)
	task, err := create(t, h, "", domain.Input{"title": "First"})
	if err != nil {
		t.Fatal(err)
	}
	if task.Key != "ERG-1" || task.Number != 1 || task.Version != 1 || task.LastEventSeq != 1 ||
		task.Status != domain.StatusInbox || task.CreatedBy != filer.ActorID || task.Ordinal != "aV" {
		t.Errorf("answer: %+v", task)
	}
	second, err := create(t, h, "", domain.Input{"title": "Second"})
	if err != nil || second.Key != "ERG-2" || second.Ordinal <= task.Ordinal {
		t.Errorf("second task %q ordinal %q after %q, %v", second.Key, second.Ordinal, task.Ordinal, err)
	}
	urgent, err := create(t, h, "", domain.Input{"title": "Urgent", "priority": "urgent"})
	if err != nil || urgent.Ordinal != "aV" {
		t.Errorf("the first urgent task starts its own band: %q, %v", urgent.Ordinal, err)
	}
}

// TestCreateTaskWritesOneEventThatFilesTheTask: the event has no source status, inbox as its
// target, the reason, and the task's fields as changes (W2-11d).
func TestCreateTaskWritesOneEventThatFilesTheTask(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	task, err := h.CreateTask(ctx, filer, ops.TaskInput{Fields: domain.Input{"title": "x"}, Reason: new("the owner asked")})
	if err != nil {
		t.Fatal(err)
	}
	events, err := h.Store.Events(ctx, ops.EventQuery{Through: highWater(t, h), Limit: 10})
	if err != nil || len(events) != 1 {
		t.Fatalf("events %+v, %v", events, err)
	}
	e := events[0]
	if e.Action != ops.OpTaskCreate || e.Entity != domain.EntityTask || e.EntityID != task.ID || e.FromStatus != nil ||
		*e.ToStatus != domain.StatusInbox || *e.Reason != "the owner asked" {
		t.Errorf("event: %+v", e)
	}
	if want := domain.TaskChanges(nil, &task); !reflect.DeepEqual(e.Changes, want) {
		t.Errorf("changes: got %+v, want %+v", e.Changes, want)
	}
}

func TestCreateTaskRefusesBeforeTheUnitOfWork(t *testing.T) {
	h := harness.NewCore(t)
	cases := map[string]struct {
		in     ops.TaskInput
		caller domain.Caller
		code   domain.Code
	}{
		"no actor":           {ops.TaskInput{Fields: domain.Input{"title": "x"}}, domain.Caller{}, domain.CodeForbidden},
		"no title":           {ops.TaskInput{Fields: domain.Input{}}, filer, domain.CodeValidationFailed},
		"a field of Ergon's": {ops.TaskInput{Fields: domain.Input{"title": "x", "version": int64(3)}}, filer, domain.CodeFieldNotWritable},
		"a blank reason":     {ops.TaskInput{Fields: domain.Input{"title": "x"}, Reason: new(" ")}, filer, domain.CodeValidationFailed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := h.CreateTask(context.Background(), c.caller, c.in)
			refused(t, err, c.code)
		})
	}
	for _, key := range []string{strings.Repeat("k", 201), "tab\there", "ünï"} {
		_, err := create(t, h, key, domain.Input{"title": "x"})
		if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeValidationFailed || r.Fields[0].Field != "idempotency_key" {
			t.Errorf("key %q: %v", key, err)
		}
	}
	if n := highWater(t, h); n != 0 {
		t.Errorf("refused calls wrote %d events", n)
	}
	if b := h.Signals.Batches(); len(b) != 0 {
		t.Errorf("refused calls sent signals: %v", b)
	}
}

func TestAnExternalRefIsOnOneTask(t *testing.T) {
	h := harness.NewCore(t)
	in := domain.Input{"title": "x", "external_ref": "e"}
	if _, err := create(t, h, "", in); err != nil {
		t.Fatal(err)
	}
	_, err := create(t, h, "", in)
	refused(t, err, domain.CodeDuplicate)
	if n := highWater(t, h); n != 1 {
		t.Errorf("the refused call left %d events", n-1)
	}
}

func TestTheKeyPrefixIsASetting(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if err := h.Store.PutSetting(ctx, domain.SettingKeyPrefix, json.RawMessage(`"OPS"`), harness.Epoch); err != nil {
		t.Fatal(err)
	}
	task, err := create(t, h, "", domain.Input{"title": "x"})
	if err != nil || task.Key != "OPS-1" {
		t.Fatalf("key %q, %v", task.Key, err)
	}
	if err := h.Store.PutSetting(ctx, domain.SettingKeyPrefix, json.RawMessage(`7`), harness.Epoch); err != nil {
		t.Fatal(err)
	}
	if _, err := create(t, h, "", domain.Input{"title": "y"}); err == nil || isRefusal(err) {
		t.Errorf("a prefix setting that is not a string is an internal error, got %v", err)
	}
}

// busyKeys is an idempotency store whose keys another unit always holds.
type busyKeys struct{ ops.IdempotencyStore }

func (busyKeys) TryLockIdempotencyKey(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}

func TestAKeyInFlightIsNotRunTwice(t *testing.T) {
	h := harness.NewCore(t, func(p *ops.Ports) { p.Idempotency = busyKeys{p.Idempotency} })
	_, err := create(t, h, "k", domain.Input{"title": "x"})
	if !errors.Is(err, ops.ErrIdempotencyInFlight) {
		t.Fatalf("want ErrIdempotencyInFlight, got %v", err)
	}
	if n := highWater(t, h); n != 0 {
		t.Errorf("an in-flight duplicate wrote %d events", n)
	}
	if _, err := create(t, h, "", domain.Input{"title": "no key"}); err != nil {
		t.Errorf("a call without a key takes no lock: %v", err)
	}
}

func TestARefusalIsKeptOnlyWhenNoAnswerWasStoredMeanwhile(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	in := domain.Input{"title": "x", "external_ref": "e"}
	if _, err := create(t, h, "", in); err != nil {
		t.Fatal(err)
	}
	_, err := create(t, h, "a", in)
	refused(t, err, domain.CodeDuplicate)
	refused, err := h.Store.IdempotencyRecord(ctx, filer.ActorID, "a") // the refusal was kept
	if err != nil {
		t.Fatal(err)
	}
	winner, err := create(t, h, "w", domain.Input{"title": "winner"})
	if err != nil {
		t.Fatal(err)
	}
	won, err := h.Store.IdempotencyRecord(ctx, filer.ActorID, "w")
	if err != nil {
		t.Fatal(err)
	}
	// Under key b, a call with this content commits its answer after the refused unit and
	// before the refusal is stored: that answer is replayed and the refusal is not kept.
	won.Fingerprint = refused.Fingerprint
	race := &racingKeys{IdempotencyStore: h.Store, appears: won}
	h2 := harness.NewCore(t, func(p *ops.Ports) {
		p.Unit, p.Tasks, p.Events, p.Settings, p.Idempotency = h.Store, h.Store, h.Store, h.Store, race
	})
	got, err := create(t, h2, "b", in)
	if err != nil || got.ID != winner.ID {
		t.Errorf("want the stored answer replayed, got %v, %v", got.ID, err)
	}
	if race.puts != 0 {
		t.Errorf("the refusal was stored over the answer (%d puts)", race.puts)
	}
}

// racingKeys finds no record on the first read of a key, and the record appears on the next.
type racingKeys struct {
	ops.IdempotencyStore
	appears ops.IdempotencyRecord
	reads   int
	puts    int
}

func (r *racingKeys) IdempotencyRecord(context.Context, uuid.UUID, string) (ops.IdempotencyRecord, error) {
	r.reads++
	if r.reads == 1 {
		return ops.IdempotencyRecord{}, ops.ErrNotFound
	}
	return r.appears, nil
}

func (r *racingKeys) PutIdempotencyRecord(ctx context.Context, rec ops.IdempotencyRecord) error {
	r.puts++
	return r.IdempotencyStore.PutIdempotencyRecord(ctx, rec)
}
