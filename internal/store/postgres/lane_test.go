package postgres_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// Lanes sort by the bytes of their keys even where the column sorts as a language does: here it
// takes English order, and capitals, which the schema refuses, to show the difference (ERG-2287).
func TestLanesSortTheSameUnderAnyCollation(t *testing.T) {
	ctx := context.Background()
	pool := scratchSchema(t)
	if _, err := pool.ExecContext(ctx, `ALTER TABLE lanes DROP CONSTRAINT lanes_key_check, ALTER COLUMN key TYPE text COLLATE "en-x-icu"`); err != nil {
		t.Fatal(err)
	}
	unit := postgres.TxUnit{DB: pool}
	store := postgres.New(unit.Handle)
	for _, k := range []string{"beta", "Zeta", "a-c", "ab", "Alpha"} {
		if err := store.PutLane(ctx, domain.Lane{ID: uuid.Must(uuid.NewV7()), Key: k, Name: k, AcceptsFrom: []string{}}); err != nil {
			t.Fatalf("PutLane %s: %v", k, err)
		}
	}
	got, err := store.Lanes(ctx)
	keys := make([]string, 0, len(got))
	for _, l := range got {
		keys = append(keys, l.Key)
	}
	if want := []string{"Alpha", "Zeta", "a-c", "ab", "any", "beta"}; err != nil || !slices.Equal(keys, want) {
		t.Fatalf("Lanes: %v %v, want %v", keys, err, want)
	}
}
