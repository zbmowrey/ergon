package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestTwoWritersNeverLoseAnUpdate is TS-4 for P-13 and E2.4: two writers each read the task and
// change it with the version they read, at the same time, on their own connections. Every
// stale write is refused with version_conflict and writes nothing; no two accepted writes were
// based on the same version (none overwrote another unseen); and each accepted write is one
// event, in version order, with the value it sent.
func TestTwoWritersNeverLoseAnUpdate(t *testing.T) {
	t.Parallel()
	const writers, each = 2, 60
	r := race{t: t, core: newCore(t, scratchDatabase(t)), accepted: map[int64]string{}}
	task, err := r.core.CreateTask(context.Background(), r.caller(), ops.TaskInput{Fields: domain.Input{"title": "contended"}})
	if err != nil {
		t.Fatal(err)
	}
	r.key = task.Key
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range each {
				r.write(w, i)
			}
		})
	}
	wg.Wait()
	r.check(writers * each)
}

// race is the two writers' shared record: the version each accepted write was based on, with
// the title it sent, and the count of stale writes refused.
type race struct {
	t        *testing.T
	core     *ops.Core
	key      string
	mu       sync.Mutex
	accepted map[int64]string
	refused  int
}

func (r *race) caller() domain.Caller {
	return domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
}

// write reads the task, then changes its title with the version it read.
func (r *race) write(w, i int) {
	ctx := context.Background()
	read, err := r.core.GetTask(ctx, r.caller(), r.key)
	if err != nil {
		r.t.Error(err)
		return
	}
	title, v := fmt.Sprintf("writer %d change %d", w, i), read.Version
	_, err = r.core.UpdateTask(ctx, r.caller(), ops.TaskUpdate{Task: r.key, Fields: domain.Input{"title": title}, ExpectedVersion: &v})
	r.mu.Lock()
	defer r.mu.Unlock()
	stale, ok := domain.RefusalOf(err)
	switch {
	case ok && stale.Code == domain.CodeVersionConflict && stale.Version > v && len(stale.ChangedFields) == 1:
		r.refused++
	case err != nil:
		r.t.Errorf("writer %d: %v", w, err)
	case r.accepted[v] != "":
		r.t.Errorf("two writes based on version %d were both accepted: one was lost", v)
	default:
		r.accepted[v] = title
	}
}

// check holds the task's version and history to the writes accepted.
func (r *race) check(calls int) {
	ctx := context.Background()
	final, err := r.core.GetTask(ctx, r.caller(), r.key)
	if err != nil || final.Version != int64(len(r.accepted))+1 || len(r.accepted)+r.refused != calls {
		r.t.Fatalf("version %d after %d accepted and %d refused writes (%v)", final.Version, len(r.accepted), r.refused, err)
	}
	history, err := r.core.TaskHistory(ctx, r.caller(), r.key, ops.Page{Limit: ops.PageMax})
	if err != nil || len(history.Events) != len(r.accepted)+1 {
		r.t.Fatalf("%d events for %d accepted writes and the create (%v)", len(history.Events), len(r.accepted), err)
	}
	for _, e := range history.Events[1:] {
		want := r.accepted[*e.TaskVersion-1]
		if len(e.Changes) != 1 || string(e.Changes[0].After) != fmt.Sprintf("%q", want) {
			r.t.Errorf("the event for version %d holds %v, want the title %q", *e.TaskVersion, e.Changes, want)
		}
	}
	r.t.Logf("%d writes accepted, %d stale writes refused", len(r.accepted), r.refused)
}
