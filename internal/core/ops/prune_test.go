package ops_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestPruneIdempotencyRemovesARedactedAnswer: the answer a scheduler's key keeps still holds the text
// redacted since; it is replayed until the key expires, and then the prune leaves nothing of it.
func TestPruneIdempotencyRemovesARedactedAnswer(t *testing.T) {
	h := harness.NewCore(t)
	ctx, c := context.Background(), scheduler(t, h, 5)
	c.IdempotencyKey = "run-1-1"
	in := sampleReport(1, domain.RunRunning)
	in.Title = new("private")
	run := report(t, h.Core, c, in).Run
	redact := ops.RedactInput{Entity: domain.EntityRun, ID: run.ID.String(), Field: "title", Reason: new("by mistake")}
	if _, err := h.Redact(ctx, domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI}, redact); err != nil {
		t.Fatal(err)
	}

	h.Clock.Advance(ops.IdempotencyRetention - time.Second)
	if n, err := h.PruneIdempotency(ctx); n != 0 || err != nil {
		t.Fatalf("pruned %d records before their time: %v", n, err)
	}
	if kept, err := h.Store.IdempotencyRecord(ctx, c.ActorID, c.IdempotencyKey); err != nil || !bytes.Contains(kept.Answer, []byte("private")) {
		t.Fatalf("the kept answer: %s %v", kept.Answer, err)
	}
	h.Clock.Advance(time.Second)
	high, _ := h.Store.HighWaterSeq(ctx)
	if n, err := h.PruneIdempotency(ctx); n != 1 || err != nil {
		t.Errorf("pruned %d records, %v; want the one", n, err)
	}
	if _, err := h.Store.IdempotencyRecord(ctx, c.ActorID, c.IdempotencyKey); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("the record after the prune: %v", err)
	}
	if again := report(t, h.Core, c, in); again.Verdict != domain.RunDuplicate || *again.Run.Title != domain.RedactedMarker {
		t.Errorf("the same call after the prune: %+v", again)
	}
	if after, _ := h.Store.HighWaterSeq(ctx); after != high {
		t.Errorf("the prune wrote %d events", after-high)
	}
}

func TestPruneIdempotencyWorksThroughABacklog(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	for i := range ops.PruneBatch + 1 {
		if err := h.Store.PutIdempotencyRecord(ctx, ops.IdempotencyRecord{Actor: domain.OwnerActorID(), Key: fmt.Sprint(i), CreatedAt: harness.Epoch}); err != nil {
			t.Fatal(err)
		}
	}
	h.Clock.Advance(ops.IdempotencyRetention)
	if n, err := h.PruneIdempotency(ctx); n != ops.PruneBatch+1 || err != nil {
		t.Errorf("pruned %d, %v; want %d", n, err, ops.PruneBatch+1)
	}
}
