package ops_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

var errBroken = errors.New("ops_test: the store failed")

// broken is the memory store with one method failing (or, for "corrupt", answering an
// idempotency record whose answer does not decode).
type broken struct {
	*memory.Store
	fail string
}

func (b broken) err(name string) error {
	if b.fail == name {
		return errBroken
	}
	return nil
}

func (b broken) NextTaskNumber(ctx context.Context) (int64, error) {
	if err := b.err("NextTaskNumber"); err != nil {
		return 0, err
	}
	return b.Store.NextTaskNumber(ctx)
}

func (b broken) LastOrdinal(ctx context.Context, p domain.Priority) (string, error) {
	if err := b.err("LastOrdinal"); err != nil {
		return "", err
	}
	return b.Store.LastOrdinal(ctx, p)
}

func (b broken) LockOrder(ctx context.Context) error {
	return errors.Join(b.err("LockOrder"), b.Store.LockOrder(ctx))
}

func (b broken) InsertTask(ctx context.Context, t domain.Task) error {
	if err := b.err("InsertTask"); err != nil {
		return err
	}
	return b.Store.InsertTask(ctx, t)
}

func (b broken) Task(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	if err := b.err("Task"); err != nil {
		return domain.Task{}, err
	}
	return b.Store.Task(ctx, id)
}

func (b broken) TaskIDByNumber(ctx context.Context, n int64) (uuid.UUID, error) {
	if err := b.err("TaskIDByNumber"); err != nil {
		return uuid.Nil, err
	}
	return b.Store.TaskIDByNumber(ctx, n)
}

func (b broken) TaskIDByExternalRef(ctx context.Context, ref string) (uuid.UUID, error) {
	if err := b.err("TaskIDByExternalRef"); err != nil {
		return uuid.Nil, err
	}
	return b.Store.TaskIDByExternalRef(ctx, ref)
}

func (b broken) Events(ctx context.Context, q ops.EventQuery) ([]domain.Event, error) {
	if err := b.err("Events"); err != nil {
		return nil, err
	}
	return b.Store.Events(ctx, q)
}

func (b broken) HighWaterSeq(ctx context.Context) (int64, error) {
	if err := b.err("HighWaterSeq"); err != nil {
		return 0, err
	}
	return b.Store.HighWaterSeq(ctx)
}

func (b broken) TryLockIdempotencyKey(ctx context.Context, actor uuid.UUID, key string) (bool, error) {
	if err := b.err("TryLockIdempotencyKey"); err != nil {
		return false, err
	}
	return b.Store.TryLockIdempotencyKey(ctx, actor, key)
}

func (b broken) IdempotencyRecord(ctx context.Context, actor uuid.UUID, key string) (ops.IdempotencyRecord, error) {
	if err := b.err("IdempotencyRecord"); err != nil {
		return ops.IdempotencyRecord{}, err
	}
	r, err := b.Store.IdempotencyRecord(ctx, actor, key)
	if err == nil && b.fail == "corrupt" {
		r.Answer = []byte("{")
	}
	return r, err
}

func (b broken) PutIdempotencyRecord(ctx context.Context, r ops.IdempotencyRecord) error {
	if err := b.err("PutIdempotencyRecord"); err != nil {
		return err
	}
	return b.Store.PutIdempotencyRecord(ctx, r)
}

func (b broken) DeleteIdempotencyRecords(ctx context.Context, through time.Time, limit int) (int, error) {
	if err := b.err("DeleteIdempotencyRecords"); err != nil {
		return 0, err
	}
	return b.Store.DeleteIdempotencyRecords(ctx, through, limit)
}

func (b broken) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	if err := b.err("Setting"); err != nil {
		return nil, err
	}
	return b.Store.Setting(ctx, key)
}

// TestAStoreFailureIsAnInternalErrorAndLeavesNothing: whatever store call fails, the operation
// returns that error (not a refusal, PL-5), and a failed write leaves no task and no event.
func TestAStoreFailureIsAnInternalErrorAndLeavesNothing(t *testing.T) {
	for _, method := range []string{
		"NextTaskNumber", "LockOrder", "LastOrdinal", "InsertTask", "Task", "TaskIDByNumber", "TaskIDByExternalRef",
		"Events", "HighWaterSeq", "TryLockIdempotencyKey", "IdempotencyRecord", "PutIdempotencyRecord", "DeleteIdempotencyRecords", "Setting",
	} {
		t.Run(method, func(t *testing.T) {
			var store *memory.Store
			h := harness.NewCore(t, func(p *ops.Ports) {
				store, _ = p.Tasks.(*memory.Store)
				b := broken{Store: store, fail: method}
				p.Tasks, p.Events, p.Idempotency, p.Settings = b, b, b, b
			})
			if failed := runEveryOperation(t, h); !failed {
				t.Errorf("no operation reached %s", method)
			}
			if high, _ := store.HighWaterSeq(context.Background()); high > 1 {
				t.Errorf("%d events written; only the set-up's one may be", high)
			}
		})
	}
}

// runEveryOperation runs each operation and reports whether one of them failed with errBroken. Any other error fails the test.
func runEveryOperation(t *testing.T, h harness.Core) bool {
	t.Helper()
	ctx := context.Background()
	c := filer
	c.IdempotencyKey = "k"
	in := ops.TaskInput{Fields: domain.Input{"title": "x", "external_ref": "e"}}
	calls := []func() error{
		func() error { _, err := h.CreateTask(ctx, c, in); return err },
		func() error { _, err := h.GetTask(ctx, filer, "ERG-1"); return err },
		func() error { _, err := h.TaskHistory(ctx, filer, "ERG-1", ops.Page{}); return err },
		func() error { _, err := h.ListEvents(ctx, filer, ops.EventFilter{}); return err },
		func() error { _, err := h.PruneIdempotency(ctx); return err },
	}
	failed := false
	for _, call := range calls {
		switch err := call(); {
		case errors.Is(err, errBroken):
			failed = true
		case err != nil && !isRefusal(err):
			t.Errorf("an error that is not the store's: %v", err)
		}
	}
	return failed
}

func TestAStoredAnswerThatDoesNotDecodeIsAnInternalError(t *testing.T) {
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Idempotency = broken{Store: store, fail: "corrupt"}
	})
	if _, err := create(t, h, "k", domain.Input{"title": "x"}); err != nil {
		t.Fatal(err)
	}
	_, err := create(t, h, "k", domain.Input{"title": "x"})
	if err == nil || isRefusal(err) {
		t.Errorf("want an internal error, got %v", err)
	}
}
