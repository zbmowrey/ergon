package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// Risk checks A4, B5 and B6 of docs/01-architecture.md section 13 (task W1-07), run through the
// framework's test client on task.create since the probe went (W2-12).

// taskInput holds a value of each column type a task uses: text, markdown, an enum, a set of
// tags, integers, a boolean, times and a JSON object.
func taskInput() ops.TaskInput {
	due := time.Date(2026, 12, 12, 1, 2, 3, 456789000, time.UTC)
	return ops.TaskInput{Fields: domain.Input{
		"title": "task ünïcödé 🙂", "description": "line one\nline \"two\" \\ {brace}", "priority": "high",
		"tags":   []string{"plain", "with-dash", "a.b", "c:d", "e/f", "null"},
		"effort": int64(3), "reversible": true, "due_at": due,
		"custom": json.RawMessage(`{"nested":{"list":[1,2.5,"three",null,true]}}`),
	}}
}

// ownerCaller is who the shell's tests call as: the built-in owner, who may do everything.
var ownerCaller = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceSystem, RequestID: "test"}

// recorder is the signals port in shell tests. check runs at each delivery, before it is kept.
type recorder struct {
	mu      sync.Mutex
	batches [][]ops.Signal
	check   func(ctx context.Context, signals []ops.Signal)
}

func (r *recorder) Committed(ctx context.Context, signals []ops.Signal) {
	if r.check != nil {
		r.check(ctx, signals)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.batches = append(r.batches, signals)
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.batches)
}

// rebuild returns a core with the production ports, some of them replaced.
func rebuild(t *testing.T, s *services.Services, change func(*ops.Ports)) *ops.Core {
	t.Helper()
	ports := s.Ports
	change(&ports)
	core, err := ops.New(ports)
	if err != nil {
		t.Fatal(err)
	}
	return core
}

// A4: the store (no framework import) runs its queries inside the test client's transaction
// through db.From(ctx), and the client's rollback undoes them.
// B6: the generated code reads back every column type a task holds on the framework's handle.
func TestA4AndB6StoreJoinsTheShellsTransactionAndItsRollback(t *testing.T) {
	var written domain.Task
	t.Run("write inside the client's transaction", func(t *testing.T) {
		client := tests.New(t)
		ctx := client.Context()
		s := services.From(ctx)
		w, err := s.Core.CreateTask(ctx, ownerCaller, taskInput())
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		written = w
		client.AssertDatabaseHas("tasks", db.Values{"id": w.ID, "title": w.Title})

		got, err := s.Core.GetTask(ctx, ownerCaller, w.ID.String())
		if err != nil {
			t.Fatalf("GetTask: %v", err)
		}
		// jsonb keeps the meaning of custom, not its bytes, so custom is compared decoded.
		changed := slices.DeleteFunc(domain.Changed(&w, &got), func(f string) bool { return f == "custom" })
		var gj, wj any
		if json.Unmarshal(got.Custom, &gj) != nil || json.Unmarshal(w.Custom, &wj) != nil || !reflect.DeepEqual(gj, wj) {
			changed = append(changed, "custom")
		}
		if len(changed) > 0 {
			t.Errorf("B6: read back differs in %v: %+v, wrote %+v", changed, got, w)
		}
	})
	if written.Title == "" {
		t.Fatal("the write did not run")
	}
	// The first client's transaction ended with its subtest and was rolled back.
	tests.New(t).AssertDatabaseMissing("tasks", db.Values{"id": written.ID})
}

type failAfterInsert struct{ ops.TaskStore }

var errAfterInsert = errors.New("failed after the insert")

func (f failAfterInsert) InsertTask(ctx context.Context, task domain.Task) error {
	if err := f.TaskStore.InsertTask(ctx, task); err != nil {
		return err
	}
	return errAfterInsert
}

// B5 inside the test client's transaction: the unit is a savepoint. A failed unit leaves no row
// and sends no signal; a good one sends its signal once.
func TestB5InsideTheClientsTransaction(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	s := services.From(ctx)
	rec := &recorder{}

	failing := rebuild(t, s, func(p *ops.Ports) { p.Signals = rec; p.Tasks = failAfterInsert{p.Tasks} })
	input := taskInput()
	input.Fields["title"] = "B5 inside " + strconv.FormatInt(time.Now().UnixNano(), 36) // the deadlock test's task stays
	if _, err := failing.CreateTask(ctx, ownerCaller, input); !errors.Is(err, errAfterInsert) {
		t.Fatalf("want the store's error, got %v", err)
	}
	client.AssertDatabaseMissing("tasks", db.Values{"title": input.Fields["title"]})
	if rec.count() != 0 {
		t.Fatalf("a failed unit sent %d signal batches", rec.count())
	}

	good := rebuild(t, s, func(p *ops.Ports) { p.Signals = rec })
	task, err := good.CreateTask(ctx, ownerCaller, input)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	client.AssertDatabaseHas("tasks", db.Values{"id": task.ID})
	if rec.count() != 1 {
		t.Fatalf("signal batches: got %d, want 1", rec.count())
	}
}

// deadlockOnce makes the first run of InsertTask lose a real deadlock against a second
// connection, on two settings rows; later runs insert as usual.
type deadlockOnce struct {
	ops.TaskStore
	outside    context.Context // a context with the application, outside any transaction
	rowA, rowB string
	mu         sync.Mutex
	runs       int
	helper     chan error
}

func (d *deadlockOnce) InsertTask(ctx context.Context, task domain.Task) error {
	d.mu.Lock()
	d.runs++
	run := d.runs
	d.mu.Unlock()
	if run > 1 {
		return d.TaskStore.InsertTask(ctx, task)
	}
	exec := func(ctx context.Context, q string, args ...any) error {
		_, err := db.From(ctx).ExecContext(ctx, q, args...)
		return err
	}
	const lock = "SELECT 1 FROM settings WHERE key = $1 FOR UPDATE"
	// This run waits first and checks for a deadlock first, so PostgreSQL cancels it, not
	// the helper (SET LOCAL deadlock_timeout needs a superuser, as in CI and local dev).
	if err := exec(ctx, "SET LOCAL deadlock_timeout = '500ms'"); err != nil {
		return err
	}
	if err := exec(ctx, lock, d.rowA); err != nil {
		return err
	}
	helperHasB := make(chan struct{})
	go func() {
		d.helper <- db.Transaction(d.outside, func(hctx context.Context) error {
			if err := exec(hctx, "SET LOCAL deadlock_timeout = '30s'"); err != nil {
				return err
			}
			if err := exec(hctx, lock, d.rowB); err != nil {
				return err
			}
			close(helperHasB)
			time.Sleep(100 * time.Millisecond) // the run below is waiting for B by now
			return exec(hctx, lock, d.rowA)
		})
	}()
	select {
	case <-helperHasB:
	case err := <-d.helper:
		d.helper <- err
		return fmt.Errorf("the helper transaction failed before it locked B: %w", err)
	}
	return exec(ctx, lock, d.rowB)
}

// B5 outside any test transaction. Under the test client every transaction, db.Outside
// included, is a savepoint of the client's (laraveltest.RefreshDatabase), so a unit there runs
// once and cannot be retried. This test therefore opens a framework connection of its own to
// the client's database copy: the bridge runs db.TransactionWithAttempts on it for real. A real
// deadlock makes it run the operation again, and the signal is sent once, after the outermost
// commit (the row is visible to another connection when the signal arrives). The task it files
// stays in the copy: its event may not be deleted (E-3), so other tests read counts, not zero.
func TestB5ADeadlockIsRetriedAndSignalledOnceAfterTheCommit(t *testing.T) {
	client := tests.New(t)
	s := services.From(client.Context())
	conn, err := db.Open(db.Config{URL: config.From(client.Context()).Database.URL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	outside := conn.Context(context.Background())

	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	rows := []string{"test.b5.a." + run, "test.b5.b." + run}
	for _, key := range rows {
		if _, err := conn.ExecContext(outside, "INSERT INTO settings (key, value, updated_at) VALUES ($1, '0', now())", key); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if _, delErr := conn.ExecContext(context.Background(), "DELETE FROM settings WHERE key = ANY($1)", rows); delErr != nil {
			t.Errorf("cleanup: %v", delErr)
		}
	})

	store := &deadlockOnce{TaskStore: s.Ports.Tasks, outside: outside, rowA: rows[0], rowB: rows[1], helper: make(chan error, 1)}
	rec := &recorder{check: func(ctx context.Context, signals []ops.Signal) {
		var n int
		// A query on the pool from another session: it sees only committed rows.
		countErr := conn.Pool().QueryRowContext(ctx, "SELECT count(*) FROM tasks WHERE id = $1", *signals[0].TaskID).Scan(&n)
		if countErr != nil || n != 1 {
			t.Errorf("the signal arrived before the row was committed (count %d, err %v)", n, countErr)
		}
	}}
	core := rebuild(t, s, func(p *ops.Ports) { p.Signals = rec; p.Tasks = store })

	if _, err := core.CreateTask(outside, ownerCaller, taskInput()); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := <-store.helper; err != nil {
		t.Fatalf("the helper transaction failed, so it, not the operation, lost the deadlock: %v", err)
	}
	if store.runs != 2 {
		t.Fatalf("the operation ran %d times, want 2 (one deadlock, one retry)", store.runs)
	}
	if rec.count() != 1 {
		t.Fatalf("signal batches: got %d, want 1", rec.count())
	}
}
