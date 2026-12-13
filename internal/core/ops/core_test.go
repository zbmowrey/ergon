package ops_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TS-1 of the core's frame: its ports, its catalogue, and the pipeline under a retried unit.

var owner = domain.Caller{ActorID: harness.CountingID(1000), Surface: domain.SurfaceAPI, RequestID: "req-1"}

func TestNewNamesEveryMissingPort(t *testing.T) {
	_, err := ops.New(ops.Ports{})
	if err == nil {
		t.Fatal("ops.New accepted no ports")
	}
	for _, port := range []string{"Clock", "IDs", "Unit", "Signals", "Tasks", "Events", "Idempotency", "Settings", "Probes", "ProbeFiles", "Blobs", "Media"} {
		if !strings.Contains(err.Error(), "port "+port+" ") {
			t.Errorf("error does not name port %s: %v", port, err)
		}
	}
}

func TestCatalogueListsEachOperationOnce(t *testing.T) {
	seen := map[string]ops.Kind{}
	for _, e := range ops.Catalogue() {
		if _, dup := seen[e.Name]; dup {
			t.Errorf("operation %s listed twice", e.Name)
		}
		seen[e.Name] = e.Kind
	}
	if seen[ops.OpTaskCreate] != ops.KindWrite || seen[ops.OpTaskGet] != ops.KindRead || seen[ops.OpEventList] != ops.KindRead {
		t.Errorf("catalogue: %v", seen)
	}
}

// retryOnce runs fn, rolls the run back as a deadlock would, then runs it again: what the
// bridge does after a deadlock (PL-3).
type retryOnce struct {
	inner ops.UnitOfWork
	runs  int
}

var errDeadlock = errors.New("deadlock detected")

func (u *retryOnce) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	err := u.inner.Do(ctx, func(ctx context.Context) error {
		u.runs++
		if err := fn(ctx); err != nil {
			return err
		}
		return errDeadlock
	})
	if !errors.Is(err, errDeadlock) {
		return err
	}
	return u.inner.Do(ctx, func(ctx context.Context) error { u.runs++; return fn(ctx) })
}

func TestAWriteSignalsOnceWhenTheUnitRunsTwice(t *testing.T) {
	unit := &retryOnce{}
	h := harness.NewCore(t, func(p *ops.Ports) { unit.inner = p.Unit; p.Unit = unit })
	task, err := h.CreateTask(context.Background(), owner, ops.TaskInput{Fields: domain.Input{"title": "once"}})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if unit.runs != 2 {
		t.Fatalf("the unit ran the operation %d times, want 2", unit.runs)
	}
	if _, err := h.Store.Task(context.Background(), harness.CountingID(1)); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("the rolled-back run's task survived: %v", err)
	}
	b := h.Signals.Batches()
	if len(b) != 1 || len(b[0]) != 1 || *b[0][0].TaskID != task.ID || *b[0][0].Seq != task.LastEventSeq {
		t.Errorf("signals: got %v, want one batch for the committed run (task %s)", b, task.ID)
	}
}
