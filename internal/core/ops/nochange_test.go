package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestAWriteThatChangesNothingWritesNoEvent: a body with no effects writes no event and sends
// no signal (E-2, S-05 criterion 2), yet its answer is kept for its key and replayed.
func TestAWriteThatChangesNothingWritesNoEvent(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	c := filer
	c.IdempotencyKey = "nothing"
	for range 2 {
		if n, err := ops.NoChange(ctx, h.Core, c, 7); err != nil || n != 7 {
			t.Fatalf("NoChange: %d, %v", n, err)
		}
	}
	_, err := ops.NoChange(ctx, h.Core, c, 8)
	refused(t, err, domain.CodeIdempotencyConflict)
	if n := highWater(t, h); n != 0 {
		t.Errorf("a write that changed nothing wrote %d events", n)
	}
	if b := h.Signals.Batches(); len(b) != 0 {
		t.Errorf("a write that changed nothing sent signals: %v", b)
	}
	if _, err := h.Store.IdempotencyRecord(ctx, filer.ActorID, "nothing"); err != nil {
		t.Errorf("the answer was not kept for its key: %v", err)
	}
}
