package transport_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestClaimReplay(t *testing.T) {
	for _, format := range []string{transport.FormatJSON, transport.FormatBrief} {
		t.Run(format, func(t *testing.T) { checkClaimReplay(t, format) })
	}
}

func checkClaimReplay(t *testing.T, format string) {
	h := harness.NewCore(t)
	ctx := t.Context()
	agent := domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceAPI}
	x, err := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "work", "goal": "test", "lane": "any"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.ReadyTask(ctx, agent, ops.TaskReady{Task: x.Key}); err != nil {
		t.Fatal(err)
	}
	// Force a cut so the stored receipt must preserve truncation too.
	for i := 0; i <= domain.BundleCommentsKept; i++ {
		body := "recent"
		if i == 0 {
			body = strings.Repeat("x", ops.BundleBudgetMin)
		}
		if _, err = h.AddComment(ctx, agent, ops.CommentAdd{Task: x.Key, Comment: domain.CommentInput{Body: &body}}); err != nil {
			t.Fatal(err)
		}
	}
	c := agent
	c.IdempotencyKey, c.Replayed = "claim", new(bool)
	in, _, err := transport.DecodeQueueClaim(map[string]any{"task": x.Key, "format": format, "max_bytes": float64(ops.BundleBudgetMin)})
	if err != nil {
		t.Fatal(err)
	}
	first, err := h.ClaimTask(ctx, c, in)
	if err != nil {
		t.Fatal(err)
	}
	if first.Bundle == nil || len(first.Bundle.Bundle.Cuts) == 0 || len(first.Bundle.Bundle.Comments) != domain.BundleCommentsKept {
		t.Fatal("expected the receipt to omit the oldest comment")
	}
	wire := func(a ops.ClaimAnswer) []byte {
		b, e := json.Marshal(transport.ClaimJSON(a, format, c.Surface))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	original := wire(first)
	if _, err = h.ReleaseAttempt(ctx, agent, ops.AttemptRelease{Attempt: first.Attempt.Attempt.ID.String(), Reason: new("handoff")}); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"released", "reassigned"} {
		if phase == "reassigned" {
			other := domain.Caller{ActorID: harness.Agent(1).ID, Surface: c.Surface}
			if _, err = h.ClaimTask(ctx, other, in); err != nil {
				t.Fatal(err)
			}
		}
		*c.Replayed = false
		again, e := h.ClaimTask(ctx, c, in)
		if e != nil || !*c.Replayed || !bytes.Equal(original, wire(again)) {
			t.Errorf("%s: expected identical replay, got %v", phase, e)
		}
	}
}
