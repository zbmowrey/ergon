package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// brokenViews is the views store with one method failing.
type brokenViews struct {
	ops.ViewStore
	fail string
}

func (b brokenViews) LockViews(ctx context.Context) error {
	return errors.Join(b.failed("lock"), b.ViewStore.LockViews(ctx))
}

func (b brokenViews) Views(ctx context.Context) ([]domain.View, error) {
	views, err := b.ViewStore.Views(ctx)
	return views, errors.Join(b.failed("read"), err)
}

func (b brokenViews) PutView(ctx context.Context, v domain.View) error {
	return errors.Join(b.failed("put"), b.ViewStore.PutView(ctx, v))
}

func (b brokenViews) DeleteView(ctx context.Context, id uuid.UUID) error {
	return errors.Join(b.failed("delete"), b.ViewStore.DeleteView(ctx, id))
}

func (b brokenViews) failed(name string) error {
	if b.fail == name {
		return errBroken
	}
	return nil
}

// TestADeleteOrDefaultStoreFailureIsTheCallsError: a failing views store is the error of
// view.delete (of a saved view and of a built-in one) and of view.set_default, the old default's
// cleared mark included.
func TestADeleteOrDefaultStoreFailureIsTheCallsError(t *testing.T) {
	ctx := context.Background()
	for _, fail := range []string{"lock", "read", "put", "delete"} {
		h := harness.NewCore(t, func(p *ops.Ports) { p.Views = brokenViews{p.Views, fail} })
		mine := domain.BuiltinViews(domain.ViewsBuiltAt())[2]
		mine.ID, mine.Slug, mine.Builtin, mine.IsDefault = uuid.New(), "mine", false, true
		if err := h.Store.PutView(ctx, mine); err != nil {
			t.Fatal(err)
		}
		deleted := errOf(h.DeleteView(ctx, ownerCaller, ops.ViewInput{ID: mine.ID}))
		hidden := errOf(h.DeleteView(ctx, ownerCaller, ops.ViewInput{ID: stuckView}))
		def := errOf(h.SetDefaultView(ctx, ownerCaller, ops.ViewInput{ID: activeView}))
		if (fail != "put") != errors.Is(deleted, errBroken) || (fail != "delete") != errors.Is(hidden, errBroken) || (fail != "delete") != errors.Is(def, errBroken) {
			t.Errorf("%s failing: delete %v, hide %v, default %v", fail, deleted, hidden, def)
		}
	}
}
