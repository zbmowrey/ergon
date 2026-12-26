package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestTwoEditsNeverCloseALoopTogether is TS-4 for P-14 and I-13: two writers, on their own
// connections, at the same moment add the two depends_on links that would together close a loop
// (A on B and B on A; then A on B, B on C and C on A). Each pass, every loop but the last link
// lands and the last one is refused with cycle: the graph lock (01#7.3) puts the edits in a line,
// so the second check sees the first link. Without it, both pass their check (decision W2-33c).
func TestTwoEditsNeverCloseALoopTogether(t *testing.T) {
	t.Parallel()
	const passes = 30
	core := newCore(t, scratchDatabase(t))
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	file := func(title string) string {
		task, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": title}})
		if err != nil {
			t.Fatal(err)
		}
		return task.Key
	}
	for pass := range passes {
		size := 2 + pass%2 // a loop of two tasks, then of three
		keys := make([]string, size)
		for i := range keys {
			keys[i] = file(fmt.Sprintf("pass %d task %d", pass, i))
		}
		errs := make([]error, size)
		var wg sync.WaitGroup
		for i := range keys {
			wg.Go(func() {
				_, errs[i] = core.AddLink(ctx, c, ops.LinkAdd{Link: domain.LinkInput{From: keys[i], To: keys[(i+1)%size], Kind: domain.LinkDependsOn}})
			})
		}
		wg.Wait()
		if refused := cyclesRefused(t, errs, size); refused != 1 {
			t.Fatalf("pass %d: %d of the %d links that close a loop were refused; want exactly one", pass, refused, size)
		}
	}
}

// cyclesRefused counts the cycle refusals naming a loop of size tasks; any other error fails.
func cyclesRefused(t *testing.T, errs []error, size int) int {
	t.Helper()
	refused := 0
	for _, err := range errs {
		if r, ok := domain.RefusalOf(err); ok && r.Code == domain.CodeCycle && len(r.Cycle) == size+1 {
			refused++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	return refused
}
