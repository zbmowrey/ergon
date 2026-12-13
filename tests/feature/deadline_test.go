package feature_test

import (
	"context"
	"errors"
	"strconv"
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

// slowAfterInsert inserts the task, then runs a query that outlasts any deadline, as a write that
// takes too long would.
type slowAfterInsert struct{ ops.TaskStore }

func (s slowAfterInsert) InsertTask(ctx context.Context, task domain.Task) error {
	if err := s.TaskStore.InsertTask(ctx, task); err != nil {
		return err
	}
	_, err := db.From(ctx).ExecContext(ctx, "SELECT pg_sleep(10)")
	return err
}

// S-08 criterion 3 on PostgreSQL: a write still running when its deadline passes (transport ends
// the request's context after 30 seconds, 04#11) is ended, and its unit of work is rolled back:
// neither the task nor an event stays, and no signal is sent. Like B5's retry test it runs on a
// connection of its own, outside the test client's transaction, so the rollback is the bridge's.
func TestS08_AC3_AWriteOverItsDeadlineIsEndedAndRolledBack(t *testing.T) {
	client := tests.New(t)
	s := services.From(client.Context())
	conn, err := db.Open(db.Config{URL: config.From(client.Context()).Database.URL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	outside := conn.Context(context.Background())
	rec := &recorder{}
	core := rebuild(t, s, func(p *ops.Ports) { p.Signals = rec; p.Tasks = slowAfterInsert{p.Tasks} })

	input := taskInput()
	input.Fields["title"] = "S08 deadline " + strconv.FormatInt(time.Now().UnixNano(), 36)
	ctx, cancel := context.WithTimeout(outside, 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = core.CreateTask(ctx, ownerCaller, input)
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("CreateTask past its deadline: %v (context %v)", err, ctx.Err())
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the write ran %v past a 300 ms deadline: it was not ended", took)
	}
	var tasks, events int
	q := "SELECT count(*) FROM tasks WHERE title = $1"
	if err := conn.Pool().QueryRowContext(outside, q, input.Fields["title"]).Scan(&tasks); err != nil {
		t.Fatal(err)
	}
	q = "SELECT count(*) FROM events WHERE action = 'task.create' AND changes::text LIKE '%' || $1 || '%'"
	if err := conn.Pool().QueryRowContext(outside, q, input.Fields["title"]).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if tasks != 0 || events != 0 || rec.count() != 0 {
		t.Errorf("after the deadline: %d tasks, %d events, %d signal batches; want none", tasks, events, rec.count())
	}
}
