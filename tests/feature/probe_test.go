package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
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

// Risk checks A4, B5 and B6 of docs/01-architecture.md section 13, run through the framework's
// test client on the walking skeleton's probe (docs/11-roadmap.md section 4.2, task W1-07).

func probeInput() domain.ProbeInput {
	seen := time.Date(2026, 12, 12, 1, 2, 3, 456789000, time.UTC)
	return domain.ProbeInput{
		Label:   "probe ünïcödé 🙂",
		Tags:    []string{"plain", "with space", "quote\"", "back\\slash", "{brace}", "comma,", "NULL", " "},
		Payload: json.RawMessage(`{"nested":{"list":[1,2.5,"three",null,true]}}`),
		Bytes:   []byte{0, 1, 127, 128, 254, 255},
		SeenAt:  &seen,
	}
}

func caller(s *services.Services) domain.Caller {
	return domain.Caller{ActorID: s.Ports.IDs.New(), Surface: domain.SurfaceSystem, RequestID: "test"}
}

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
// B6: the generated code reads back every column type the probe holds on the framework's handle.
func TestA4AndB6StoreJoinsTheShellsTransactionAndItsRollback(t *testing.T) {
	var written domain.Probe
	t.Run("write inside the client's transaction", func(t *testing.T) {
		client := tests.New(t)
		ctx := client.Context()
		s := services.From(ctx)
		p, err := s.Core.ProbeWrite(ctx, caller(s), probeInput())
		if err != nil {
			t.Fatalf("ProbeWrite: %v", err)
		}
		written = p
		client.AssertDatabaseHas("probes", db.Values{"id": p.ID, "label": p.Label})

		got, err := s.Core.ProbeRead(ctx, caller(s), p.ID)
		if err != nil {
			t.Fatalf("ProbeRead: %v", err)
		}
		if !reflect.DeepEqual(got.Tags, p.Tags) || string(got.Bytes) != string(p.Bytes) ||
			!got.CreatedAt.Equal(p.CreatedAt) || got.SeenAt == nil || !got.SeenAt.Equal(*p.SeenAt) {
			t.Errorf("B6: read back %+v, wrote %+v", got, p)
		}
		var gj, wj any
		_ = json.Unmarshal(got.Payload, &gj)
		_ = json.Unmarshal(p.Payload, &wj)
		if !reflect.DeepEqual(gj, wj) {
			t.Errorf("B6: payload read back %s, wrote %s", got.Payload, p.Payload)
		}
	})
	if written.Label == "" {
		t.Fatal("the write did not run")
	}
	// The first client's transaction ended with its subtest and was rolled back.
	tests.New(t).AssertDatabaseMissing("probes", db.Values{"id": written.ID})
}

type failAfterInsert struct{ ops.ProbeStore }

var errAfterInsert = errors.New("failed after the insert")

func (f failAfterInsert) InsertProbe(ctx context.Context, p domain.Probe) error {
	if err := f.ProbeStore.InsertProbe(ctx, p); err != nil {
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

	failing := rebuild(t, s, func(p *ops.Ports) { p.Signals = rec; p.Probes = failAfterInsert{p.Probes} })
	if _, err := failing.ProbeWrite(ctx, caller(s), probeInput()); !errors.Is(err, errAfterInsert) {
		t.Fatalf("want the store's error, got %v", err)
	}
	client.AssertDatabaseCount("probes", 0)
	if rec.count() != 0 {
		t.Fatalf("a failed unit sent %d signal batches", rec.count())
	}

	good := rebuild(t, s, func(p *ops.Ports) { p.Signals = rec })
	p, err := good.ProbeWrite(ctx, caller(s), probeInput())
	if err != nil {
		t.Fatalf("ProbeWrite: %v", err)
	}
	client.AssertDatabaseHas("probes", db.Values{"id": p.ID})
	if rec.count() != 1 {
		t.Fatalf("signal batches: got %d, want 1", rec.count())
	}
}

// deadlockOnce makes the first run of InsertProbe lose a real deadlock against a second
// connection; later runs insert as usual.
type deadlockOnce struct {
	ops.ProbeStore
	outside    context.Context // a context with the application, outside any transaction
	rowA, rowB any
	mu         sync.Mutex
	runs       int
	helper     chan error
}

func (d *deadlockOnce) InsertProbe(ctx context.Context, p domain.Probe) error {
	d.mu.Lock()
	d.runs++
	run := d.runs
	d.mu.Unlock()
	if run > 1 {
		return d.ProbeStore.InsertProbe(ctx, p)
	}
	exec := func(ctx context.Context, q string, args ...any) error {
		_, err := db.From(ctx).ExecContext(ctx, q, args...)
		return err
	}
	// This run waits first and checks for a deadlock first, so PostgreSQL cancels it, not
	// the helper (SET LOCAL deadlock_timeout needs a superuser, as in CI and local dev).
	if err := exec(ctx, "SET LOCAL deadlock_timeout = '500ms'"); err != nil {
		return err
	}
	if err := exec(ctx, "SELECT 1 FROM probes WHERE id = $1 FOR UPDATE", d.rowA); err != nil {
		return err
	}
	helperHasB := make(chan struct{})
	go func() {
		d.helper <- db.Transaction(d.outside, func(hctx context.Context) error {
			if err := exec(hctx, "SET LOCAL deadlock_timeout = '30s'"); err != nil {
				return err
			}
			if err := exec(hctx, "SELECT 1 FROM probes WHERE id = $1 FOR UPDATE", d.rowB); err != nil {
				return err
			}
			close(helperHasB)
			time.Sleep(100 * time.Millisecond) // the run below is waiting for B by now
			return exec(hctx, "SELECT 1 FROM probes WHERE id = $1 FOR UPDATE", d.rowA)
		})
	}()
	select {
	case <-helperHasB:
	case err := <-d.helper:
		d.helper <- err
		return fmt.Errorf("the helper transaction failed before it locked B: %w", err)
	}
	return exec(ctx, "SELECT 1 FROM probes WHERE id = $1 FOR UPDATE", d.rowB)
}

// B5 outside any test transaction. Under the test client every transaction, db.Outside
// included, is a savepoint of the client's (laraveltest.RefreshDatabase), so a unit there runs
// once and cannot be retried. This test therefore opens a framework connection of its own to
// the client's database copy: the bridge runs db.TransactionWithAttempts on it for real. A real
// deadlock makes it run the operation again, and the signal is sent once, after the outermost
// commit (the row is visible to another connection when the signal arrives).
func TestB5ADeadlockIsRetriedAndSignalledOnceAfterTheCommit(t *testing.T) {
	client := tests.New(t)
	s := services.From(client.Context())
	conn, err := db.Open(db.Config{URL: config.From(client.Context()).Database.URL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	outside := conn.Context(context.Background())
	base := rebuild(t, s, func(*ops.Ports) {})

	a, err := base.ProbeWrite(outside, caller(s), probeInput())
	if err != nil {
		t.Fatal(err)
	}
	b, err := base.ProbeWrite(outside, caller(s), probeInput())
	if err != nil {
		t.Fatal(err)
	}
	created := []any{a.ID, b.ID}
	t.Cleanup(func() {
		for _, id := range created {
			if _, delErr := conn.ExecContext(context.Background(), "DELETE FROM probes WHERE id = $1", id); delErr != nil {
				t.Errorf("cleanup: %v", delErr)
			}
		}
	})

	store := &deadlockOnce{ProbeStore: s.Ports.Probes, outside: outside, rowA: a.ID, rowB: b.ID, helper: make(chan error, 1)}
	rec := &recorder{check: func(ctx context.Context, signals []ops.Signal) {
		var n int
		// A query on the pool from another session: it sees only committed rows.
		countErr := conn.Pool().QueryRowContext(ctx, "SELECT count(*) FROM probes WHERE id = $1", *signals[0].TaskID).Scan(&n)
		if countErr != nil || n != 1 {
			t.Errorf("the signal arrived before the row was committed (count %d, err %v)", n, countErr)
		}
	}}
	core := rebuild(t, s, func(p *ops.Ports) { p.Signals = rec; p.Probes = store })

	p, err := core.ProbeWrite(outside, caller(s), probeInput())
	if err != nil {
		t.Fatalf("ProbeWrite: %v", err)
	}
	created = append(created, p.ID)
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
