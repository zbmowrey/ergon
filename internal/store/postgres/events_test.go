package postgres_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

var (
	actor = uuid.MustParse("00000000-0000-7000-8000-0000000000bb")
	epoch = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
)

// TestTheDatabaseRefusesToChangeOrRemoveAnEvent: I-2 and E-3 hold in the database itself, not
// only in the code above it (01#7.2).
func TestTheDatabaseRefusesToChangeOrRemoveAnEvent(t *testing.T) {
	pool := scratchSchema(t)
	unit := postgres.TxUnit{DB: pool}
	store := postgres.New(unit.Handle)
	task, err := domain.NewTask(domain.Filing{ID: uuid.Must(uuid.NewV7()), Number: 1, By: actor}, domain.Input{"title": "Kept"}, domain.WriterProducer, epoch)
	if err != nil {
		t.Fatal(err)
	}
	task.Ordinal = domain.OrdinalAfter("")
	err = unit.Do(context.Background(), func(ctx context.Context) error {
		if insertErr := store.InsertTask(ctx, task); insertErr != nil {
			return insertErr
		}
		_, appendErr := store.AppendEvent(ctx, domain.Event{
			ID: uuid.Must(uuid.NewV7()), OccurredAt: epoch, Actor: actor, Surface: domain.SurfaceAPI,
			Action: domain.OpTaskCreate, Entity: domain.EntityTask, EntityID: task.ID, TaskID: &task.ID, TaskVersion: &task.Version,
		})
		return appendErr
	})
	if err != nil {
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
