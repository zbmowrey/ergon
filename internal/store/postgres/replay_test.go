package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// stopsMidCall is the event store of a server that stops in the middle of a call: the task's row
// is written, and before its event the call's connection ends, as it does when the process dies.
type stopsMidCall struct {
	ops.EventStore
	unit postgres.TxUnit
}

func (s stopsMidCall) AppendEvent(ctx context.Context, _ domain.Event) (int64, error) {
	_, err := s.unit.Handle(ctx).ExecContext(ctx, "SELECT pg_terminate_backend(pg_backend_pid())")
	if err == nil {
		return 0, errors.New("the connection outlived its own end")
	}
	return 0, err
}

// TestAStoppedCallLeavesNoHalfWrittenTask is P-02 criterion 3 and E2.4 on real PostgreSQL (TS-4):
// a filing whose connection ends after the task's row and before its event leaves no task, no
// event and no record for its key, and is not a refusal; the retry with the same key then files
// the task once, and a second retry replays it.
func TestAStoppedCallLeavesNoHalfWrittenTask(t *testing.T) {
	pool := scratchSchema(t)
	stopping := newCore(t, pool, func(p *ops.Ports) {
		unit := postgres.TxUnit{DB: pool}
		p.Events = stopsMidCall{EventStore: postgres.New(unit.Handle), unit: unit}
	})
	ctx := context.Background()
	caller := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI, IdempotencyKey: "p02-stop"}
	in := ops.TaskInput{Fields: domain.Input{"title": "filed while the server stopped"}}
	_, err := stopping.CreateTask(ctx, caller, in)
	if _, refused := domain.RefusalOf(err); err == nil || refused {
		t.Fatalf("the stopped call answered %v; want a failure that is not a refusal", err)
	}
	if rows := count(t, pool); rows != [3]int{} {
		t.Fatalf("after the stopped call: %d tasks, %d events, %d keys; want none", rows[0], rows[1], rows[2])
	}
	core := newCore(t, pool)
	first, err := core.CreateTask(ctx, caller, in)
	if err != nil {
		t.Fatalf("the retry with the same key: %v", err)
	}
	again, err := core.CreateTask(ctx, caller, in)
	if err != nil || again.ID != first.ID || again.Version != 1 {
		t.Fatalf("the second retry: %v %v, want the first answer (%v)", again.ID, err, first.ID)
	}
	if rows := count(t, pool); rows != [3]int{1, 1, 1} {
		t.Errorf("after the retries: %d tasks, %d events, %d keys; want one of each", rows[0], rows[1], rows[2])
	}
}

// count is the number of tasks, events and idempotency records.
func count(t *testing.T, pool *sql.DB) [3]int {
	t.Helper()
	var n [3]int
	err := pool.QueryRowContext(context.Background(),
		"SELECT (SELECT count(*) FROM tasks), (SELECT count(*) FROM events), (SELECT count(*) FROM idempotency_keys)").Scan(&n[0], &n[1], &n[2])
	if err != nil {
		t.Fatal(err)
	}
	return n
}
