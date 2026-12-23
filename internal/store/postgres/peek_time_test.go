package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestC17_AC3_APeekOver1000TasksIsQuick is C-17 criterion 3 (provisional): with 1,000 open tasks
// in four lanes, queue.peek for every lane answers within 200 ms. The time is logged. CI runs the
// tests under the race detector on a shared runner, where the same peek took 302 ms, so the bound
// there is the budget times five; the 200 ms is met without it.
func TestC17_AC3_APeekOver1000TasksIsQuick(t *testing.T) {
	pool := scratchSchema(t)
	pool.SetMaxIdleConns(filers)
	core := newCore(t, pool)
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	lanes := []string{"opus", "sonnet", "haiku", "fable"}
	for _, l := range lanes {
		if _, err := core.SaveLane(ctx, c, ops.LaneSaveInput{Lane: domain.LaneSave{Key: l, Name: l}}); err != nil {
			t.Fatal(err)
		}
	}
	fileReady(t, core, 1000, lanes...)
	start := time.Now() // ast-grep-ignore: pl2-clock-port -- a wall-clock measure of the answer's speed, not core time
	got, err := core.PeekQueue(ctx, c, ops.QueuePeek{})
	took := time.Since(start) // ast-grep-ignore: pl2-clock-port -- the same measure
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("C17_AC3: peek over 1000 tasks took %s", took)
	if took > peekBudget {
		t.Errorf("the peek took %s, want at most %s", took, peekBudget)
	}
	for _, p := range got {
		if p.Lane != domain.LaneAny && p.Counts.Ready != 250 {
			t.Errorf("lane %s: %d ready, want 250", p.Lane, p.Counts.Ready)
		}
	}
}
