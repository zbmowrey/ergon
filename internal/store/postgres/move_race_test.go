package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestTwoMoversIntoOneGapNeverSharePlace is TS-4 for P-07 criterion 3: two writers, on their own
// connections, at the same moment move different tasks just after the same task. Each pass both
// moves land, both tasks sit between that task and its old neighbour, and no two tasks of the band
// share an ordinal: the order lock (W2-28a) puts the moves in a line, so the second reads the
// first one's place. Without it, both pick the same middle.
func TestTwoMoversIntoOneGapNeverSharePlace(t *testing.T) {
	t.Parallel()
	const passes = 30
	core := newCore(t, scratchDatabase(t))
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	file := func(title string) domain.Task {
		task, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": title}})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	for pass := range passes {
		a, b := file(fmt.Sprintf("pass %d A", pass)), file(fmt.Sprintf("pass %d B", pass))
		movers := []domain.Task{file(fmt.Sprintf("pass %d P", pass)), file(fmt.Sprintf("pass %d Q", pass))}
		moved := make([]domain.Task, len(movers))
		errs := make([]error, len(movers))
		var wg sync.WaitGroup
		for i, m := range movers {
			wg.Go(func() {
				moved[i], errs[i] = core.MoveTask(ctx, c, ops.TaskMove{Task: m.Key, Move: domain.MoveInput{After: &a.Key}, ExpectedVersion: &m.Version})
			})
		}
		wg.Wait()
		movedApart(t, pass, [2]domain.Task{a, b}, moved, errs)
	}
}

// movedApart holds one pass's two moves to the gap: both landed, between its two tasks, apart.
func movedApart(t *testing.T, pass int, gap [2]domain.Task, moved []domain.Task, errs []error) {
	t.Helper()
	a, b := gap[0], gap[1]
	for i := range moved {
		if errs[i] != nil {
			t.Fatalf("pass %d: move %d: %v", pass, i, errs[i])
		}
		if o := moved[i].Ordinal; o <= a.Ordinal || o >= b.Ordinal {
			t.Fatalf("pass %d: %q is not between %q and %q", pass, o, a.Ordinal, b.Ordinal)
		}
	}
	if moved[0].Ordinal == moved[1].Ordinal {
		t.Fatalf("pass %d: both moves took %q", pass, moved[0].Ordinal)
	}
}
