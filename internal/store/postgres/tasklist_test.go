package postgres_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// counting is a handle that counts the statements it runs.
type counting struct {
	db *sql.DB
	n  int
}

func (c *counting) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	c.n++
	return c.db.ExecContext(ctx, q, args...)
}

func (c *counting) PrepareContext(ctx context.Context, q string) (*sql.Stmt, error) {
	c.n++
	return c.db.PrepareContext(ctx, q)
}

func (c *counting) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n++
	return c.db.QueryContext(ctx, q, args...)
}

func (c *counting) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n++
	return c.db.QueryRowContext(ctx, q, args...)
}

// TestTaskListReadsAPageInOneStatement: a page of one task and a page of 200, tags and all, take
// one statement each, never one per task, filtered on the holder and waiting_on_owner too (W2-23, 01#7.5).
func TestTaskListReadsAPageInOneStatement(t *testing.T) {
	handle := &counting{db: scratchSchema(t)}
	store := postgres.New(func(context.Context) postgres.DBTX { return handle })
	ctx := context.Background()
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	for n := range int64(210) {
		task, err := domain.NewTask(domain.Filing{ID: uuid.New(), Number: n + 1, By: uuid.New()},
			domain.Input{"title": "Counted", "tags": []string{"a", "b"}}, domain.WriterProducer, at)
		if err != nil {
			t.Fatal(err)
		}
		task.Ordinal = domain.OrdinalAfter("")
		if err := store.InsertTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	q := domain.TaskQuery{Filter: domain.TaskFilter{Tags: []string{"a"}}, Sort: domain.TaskSort{Key: domain.SortOrder}}
	waiting := q
	waiting.Filter.WaitingOnOwner = new(false)
	held := waiting
	held.Filter.Holders = []string{"nobody"}
	handle.n = 0
	if page, err := store.ListTasks(ctx, ops.TaskListQuery{Query: held, Limit: 200}); err != nil || len(page) != 0 || handle.n != 1 {
		t.Errorf("held by nobody: %d tasks, %v, in %d statements; want none in 1", len(page), err, handle.n)
	}
	for limit, q := range map[int]domain.TaskQuery{1: q, 50: q, 200: waiting} {
		handle.n = 0
		page, err := store.ListTasks(ctx, ops.TaskListQuery{Query: q, After: &domain.Position{Rank: 2, Ordinal: "a", Number: 1}, Limit: limit})
		if err != nil || len(page) != limit || len(page[0].Tags) != 2 {
			t.Fatalf("a page of %d: %d tasks, %v", limit, len(page), err)
		}
		if handle.n != 1 {
			t.Errorf("a page of %d tasks ran %d statements; want 1", limit, handle.n)
		}
	}
}
