package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// TestThePruneLeavesAKeyInUse: a call that takes an expired key again holds its row until it commits.
// The prune neither waits for it nor deletes the new record.
func TestThePruneLeavesAKeyInUse(t *testing.T) {
	db := scratchSchema(t)
	unit := postgres.TxUnit{DB: db}
	store := postgres.New(unit.Handle)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now := harness.Epoch
	r := ops.IdempotencyRecord{Actor: actor, Key: "again", Operation: "run.report", Answer: []byte("{}"), CreatedAt: now.Add(-2 * ops.IdempotencyRetention)}
	if err := store.PutIdempotencyRecord(ctx, r); err != nil {
		t.Fatal(err)
	}
	prune := func(ctx context.Context) {
		if n, err := store.DeleteIdempotencyRecords(ctx, now.Add(-ops.IdempotencyRetention), 10); n != 0 || err != nil {
			t.Errorf("pruned %d, %v; want none", n, err)
		}
	}
	if err := unit.Do(ctx, func(tx context.Context) error {
		r.CreatedAt = now
		if err := store.PutIdempotencyRecord(tx, r); err != nil {
			return err
		}
		prune(ctx) // on a connection of its own, while the unit is open
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	prune(ctx)
	if _, err := store.IdempotencyRecord(ctx, actor, "again"); err != nil {
		t.Errorf("the key in use: %v", err)
	}
}
