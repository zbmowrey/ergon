package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

var actor = domain.OwnerActorID()

// newCore is the core over the store, its own pool and a plain database/sql unit of work: the
// plain side, no framework (TS-4). Each change may replace a port.
func newCore(t *testing.T, pool *sql.DB, change ...func(*ops.Ports)) *ops.Core {
	t.Helper()
	unit := postgres.TxUnit{DB: pool}
	store := postgres.New(unit.Handle)
	ports := ops.Ports{
		Clock: harness.NewClock(harness.Epoch), IDs: &harness.CountingIDs{}, Unit: unit, Signals: &harness.Recorder{},
		Tasks: store, Actors: store, Lanes: store, Tags: store, Attachments: store, Links: store, Comments: store, Attempts: store, Questions: store, Queue: store, Events: store, Idempotency: store, Settings: store,
		Credentials: store, Views: store, Runs: store, Passkeys: store, Secrets: &harness.CountingSecrets{}, Blobs: store, Media: harness.MediaTypes(),
	}
	for _, c := range change {
		c(&ports)
	}
	core, err := ops.New(ports)
	if err != nil {
		t.Fatal(err)
	}
	return core
}

// TestTheDatabaseRefusesToChangeOrRemoveAnEvent: I-2 and E-3 hold in the database itself, not
// only in the code above it (01#7.2).
func TestTheDatabaseRefusesToChangeOrRemoveAnEvent(t *testing.T) {
	pool := scratchSchema(t)
	core := newCore(t, pool)
	caller := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.CreateTask(context.Background(), caller, ops.TaskInput{Fields: domain.Input{"title": "Kept"}}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"UPDATE events SET reason = 'rewritten' WHERE seq = 1",
		"UPDATE events SET seq = 2",
		"DELETE FROM events WHERE seq = 1",
		"TRUNCATE events",
	} {
		_, err := pool.ExecContext(context.Background(), stmt)
		if err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: want the append-only refusal, got %v", stmt, err)
		}
	}
	var n int
	var reason sql.NullString
	if err := pool.QueryRowContext(context.Background(), "SELECT count(*), max(reason) FROM events").Scan(&n, &reason); err != nil || n != 1 || reason.Valid {
		t.Errorf("events after the attempts: %d, reason %v, %v", n, reason, err)
	}
}

// TestAKeyHeldByAUnitStillRunningIsNotWaitedFor: IK-5. The lock is tried, so the second unit
// learns at once that the first still runs, and takes the key once the first has committed.
func TestAKeyHeldByAUnitStillRunningIsNotWaitedFor(t *testing.T) {
	pool := scratchSchema(t)
	unit := postgres.TxUnit{DB: pool}
	store := postgres.New(unit.Handle)
	held, release, done := make(chan struct{}), make(chan struct{}), make(chan error)
	go func() {
		done <- unit.Do(context.Background(), func(ctx context.Context) error {
			if ok, err := store.TryLockIdempotencyKey(ctx, actor, "k"); err != nil || !ok {
				return fmt.Errorf("first lock: %v %w", ok, err)
			}
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	try := func() bool {
		var got bool
		err := unit.Do(context.Background(), func(ctx context.Context) (err error) {
			got, err = store.TryLockIdempotencyKey(ctx, actor, "k")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// A unit that waited for the lock would wait until release, which comes only after this.
	second := make(chan bool, 1)
	go func() { second <- try() }()
	select {
	case took := <-second:
		if took {
			t.Error("a second unit took a key the first still holds")
		}
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("the second unit waited for the lock")
	}
	other := false // keys are per actor (IK-3)
	_ = unit.Do(context.Background(), func(ctx context.Context) (err error) {
		other, err = store.TryLockIdempotencyKey(ctx, uuid.Must(uuid.NewV7()), "k")
		return err
	})
	if !other {
		t.Error("another actor's key with the same name was held")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !try() {
		t.Error("the key stayed held after its unit ended")
	}
}

// TestSeqHasNoGapUnderParallelWriters is TS-4's small run for E2.4: writers file tasks at the
// same time while a reader follows event.list from the last seq it saw. The reader never sees
// a gap or a seq go back (S-12 criteria 1 and 2), and at the end the seqs are 1 to N with each
// task's last_event_seq on its one event.
func TestSeqHasNoGapUnderParallelWriters(t *testing.T) {
	t.Parallel()
	const writers, each = 8, 25
	pool := scratchDatabase(t)
	core := newCore(t, pool)
	caller := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	ctx := context.Background()

	stop := make(chan struct{})
	readerDone := make(chan error)
	go func() { readerDone <- follow(ctx, core, caller, stop) }()

	for _, err := range fileInParallel(ctx, core, caller, writers, each) {
		t.Error(err)
	}
	close(stop)
	if err := <-readerDone; err != nil {
		t.Error(err)
	}

	page, err := core.ListEvents(ctx, caller, ops.EventFilter{Limit: ops.PageMax})
	if err != nil {
		t.Fatal(err)
	}
	if page.HighWaterSeq != writers*each || len(page.Events) != writers*each || page.More {
		t.Fatalf("high water %d, %d events, more %v; want %d", page.HighWaterSeq, len(page.Events), page.More, writers*each)
	}
	for i, e := range page.Events {
		if e.Seq != int64(i+1) {
			t.Fatalf("event %d has seq %d", i, e.Seq)
		}
		task, err := core.GetTask(ctx, caller, e.TaskID.String())
		if err != nil || task.LastEventSeq != e.Seq || task.Version != 1 {
			t.Errorf("task of seq %d: last_event_seq %d version %d, %v", e.Seq, task.LastEventSeq, task.Version, err)
		}
	}
}

// fileInParallel has writers file each tasks apiece, all at once, and returns their errors.
func fileInParallel(ctx context.Context, core *ops.Core, caller domain.Caller, writers, each int) []error {
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	for w := range writers {
		wg.Go(func() {
			for i := range each {
				in := ops.TaskInput{Fields: domain.Input{"title": fmt.Sprintf("writer %d task %d", w, i)}}
				if _, err := core.CreateTask(ctx, caller, in); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return errs
}

// follow reads event.list from the last seq it saw until stop, then once more, and fails on
// the first gap or step back.
func follow(ctx context.Context, core *ops.Core, caller domain.Caller, stop <-chan struct{}) error {
	var last int64
	for {
		select {
		case <-stop:
			return drain(ctx, core, caller, last)
		default:
		}
		next, err := readFrom(ctx, core, caller, last)
		if err != nil {
			return err
		}
		last = next
	}
}

func drain(ctx context.Context, core *ops.Core, caller domain.Caller, last int64) error {
	for {
		next, err := readFrom(ctx, core, caller, last)
		if err != nil || next == last {
			return err
		}
		last = next
	}
}

var errGap = errors.New("event.list showed a gap")

func readFrom(ctx context.Context, core *ops.Core, caller domain.Caller, last int64) (int64, error) {
	page, err := core.ListEvents(ctx, caller, ops.EventFilter{After: last, Limit: ops.PageMax})
	if err != nil {
		return last, err
	}
	for _, e := range page.Events {
		if e.Seq != last+1 {
			return last, fmt.Errorf("%w: after seq %d came %d", errGap, last, e.Seq)
		}
		last = e.Seq
	}
	if page.HighWaterSeq < last {
		return last, fmt.Errorf("high water %d is below seq %d already read", page.HighWaterSeq, last)
	}
	return last, nil
}
