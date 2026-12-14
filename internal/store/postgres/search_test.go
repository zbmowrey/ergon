package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// TestSearchFindsATaskAmongFiveThousand is P-04 criterion 1's timing (W3-06): among 5,000 made-up
// tasks, a phrase from one task's title finds it in the first 10 hits in under a second. The time
// is logged (go test -v -run SearchFinds) for the row's evidence.
func TestSearchFindsATaskAmongFiveThousand(t *testing.T) {
	pool := scratchSchema(t)
	store := postgres.New(func(context.Context) postgres.DBTX { return pool })
	ctx := context.Background()
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	task, err := domain.NewTask(domain.Filing{ID: uuid.New(), Number: 1, By: uuid.New()},
		domain.Input{"title": "Cobalt pipeline stalls on Fridays", "owner_words": "it stops every week"}, domain.WriterProducer, at)
	if err != nil {
		t.Fatal(err)
	}
	task.Ordinal = domain.OrdinalAfter("")
	if err = store.InsertTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	// 4,999 copies of it with made-up words: each title and description from md5 hex words and a
	// few common ones, so the index has many lexemes and "pipeline" alone matches a fifth of them.
	if _, err = pool.ExecContext(ctx, `INSERT INTO tasks SELECT (jsonb_populate_record(b, jsonb_build_object(
		'id', gen_random_uuid(), 'number', 1 + g,
		'title', 'Made up ' || substr(md5(g::text), 1, 8) || CASE WHEN g % 5 = 0 THEN ' pipeline' ELSE ' report' END,
		'owner_words', repeat(md5((g * 7)::text) || ' work item ', 20),
		'goal', 'Finish ' || md5((g * 3)::text)))).*
		FROM tasks AS b, generate_series(1, 4999) AS g WHERE b.number = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.ExecContext(ctx, "ANALYZE tasks"); err != nil {
		t.Fatal(err)
	}
	// ast-grep-ignore: pl2-clock-port -- P04_AC1 measures the search's wall time, not core time
	start := time.Now()
	hits, err := store.SearchTasks(ctx, ops.TaskSearchQuery{Phrase: "cobalt pipeline", Limit: 10})
	// ast-grep-ignore: pl2-clock-port -- the wall time of the search above
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("P04_AC1: search over 5,000 tasks took %v, %d hits", took, len(hits))
	if len(hits) == 0 || hits[0].Task.ID != task.ID || took >= time.Second {
		t.Fatalf("want ERG-1 first within a second; took %v, hits %+v", took, hits)
	}
}
