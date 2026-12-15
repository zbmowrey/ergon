package postgres_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// TestABlobReadOnAnEndedContextFails: a chunk that cannot be fetched ends the read with an error,
// not with a short file.
func TestABlobReadOnAnEndedContextFails(t *testing.T) {
	pool := scratchSchema(t)
	store := postgres.New(func(context.Context) postgres.DBTX { return pool })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := store.OpenBlob(ctx, uuid.Must(uuid.NewV7()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := io.ReadAll(r); err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("reading on an ended context: %v, want the query's error", err)
	}
}
