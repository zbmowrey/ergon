package ops_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// brokenOrder adds to brokenDrop the store methods that place a task in the order (13.5).
type brokenOrder struct{ brokenDrop }

func (b brokenOrder) LockOrder(ctx context.Context) error {
	return errors.Join(b.err("LockOrder"), b.Store.LockOrder(ctx))
}

func (b brokenOrder) LastOrdinal(ctx context.Context, p domain.Priority) (string, error) {
	if err := b.err("LastOrdinal"); err != nil {
		return "", err
	}
	return b.Store.LastOrdinal(ctx, p)
}

func (b brokenOrder) OrdinalNext(ctx context.Context, p domain.Priority, of string, above bool, except uuid.UUID) (string, error) {
	if err := b.err("OrdinalNext"); err != nil {
		return "", err
	}
	return b.Store.OrdinalNext(ctx, p, of, above, except)
}

// ordering files n tasks on a core whose store method *fail names fails once it is set.
func ordering(t *testing.T, fail *string, n int) (harness.Core, domain.Caller, []string) {
	t.Helper()
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		b := brokenOrder{brokenDrop{brokenLinks{Store: store, fail: fail}}}
		p.Links, p.Tasks = b, b
	})
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	return h, agent, file(t, h, agent, n)
}

// OR-3: a new priority puts the task at the end of the new band, in the same event; the answer
// names the ordinal among the changed fields.
func TestANewPriorityGoesToTheEndOfItsBand(t *testing.T) {
	fail := ""
	h, agent, k := ordering(t, &fail, 3)
	for _, key := range k[1:] {
		if _, err := update(h, agent, key, 1, domain.Input{"priority": "high"}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := update(h, agent, k[0], 1, domain.Input{"priority": "high"})
	if err != nil || !slices.Equal(got.Changed, []string{"priority", "ordinal"}) || got.Task.Version != 2 {
		t.Fatalf("task.update: %+v, %v", got, err)
	}
	last, _ := h.GetTask(context.Background(), agent, k[2])
	if got.Task.Ordinal <= last.Ordinal {
		t.Errorf("ordinal %q is not after the band's last, %q", got.Task.Ordinal, last.Ordinal)
	}
}

// A store failure while a write places a task is its error, not a refusal (PL-5), and writes no event.
func TestAnOrderStoreFailureLeavesNothing(t *testing.T) {
	for _, method := range []string{"LockOrder", "LastOrdinal"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h, agent, k := ordering(t, &fail, 1)
			before, _ := h.Store.HighWaterSeq(context.Background())
			fail = method
			if _, err := update(h, agent, k[0], 1, domain.Input{"priority": "low"}); !errors.Is(err, errBroken) {
				t.Errorf("task.update: %v; want the store's failure", err)
			}
			if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}
