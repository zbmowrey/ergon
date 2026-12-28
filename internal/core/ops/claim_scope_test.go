package ops_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// A replayed claim answers from its stored receipt, so a token that may no longer read the bundle
// gets the claim without it.
func TestAReplayUnderANarrowerTokenHasNoBundle(t *testing.T) {
	r := newQueueRig(t)
	x := r.ready("work", domain.LaneAny, domain.PriorityNormal)
	c := r.one
	c.IdempotencyKey = "narrow"
	q := ops.QueueClaim{Task: &x.Key}
	if first := r.claim(c, q); first.Bundle == nil {
		t.Fatal("the claim came with no bundle")
	}
	c.Scopes = []domain.Capability{domain.CapConsume}
	again := r.claim(c, q)
	if !again.Claimed || again.Bundle != nil {
		t.Fatalf("replay: claimed %v, bundle %v", again.Claimed, again.Bundle != nil)
	}
}
