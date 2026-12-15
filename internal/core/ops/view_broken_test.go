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

// TestAViewStoreFailureIsTheCallsError: a failing views store is the error of every view
// operation that reaches it; each call runs on its own core, with one saved view.
func TestAViewStoreFailureIsTheCallsError(t *testing.T) {
	ctx := context.Background()
	mine := saveView(t, harness.NewCore(t), domain.ViewSave{Name: "Mine", Kind: domain.ViewList}).View
	version := mine.Version
	calls := map[string]func(h harness.Core) error{
		"create": func(h harness.Core) error {
			return errOf(h.SaveView(ctx, ownerCaller, ops.ViewSaveInput{View: domain.ViewSave{Name: "New", Kind: domain.ViewList}}))
		},
		"replace": func(h harness.Core) error {
			return errOf(h.SaveView(ctx, ownerCaller, ops.ViewSaveInput{View: domain.ViewSave{ID: &mine.ID, ExpectedVersion: &version, Name: "Mine", Kind: domain.ViewBoard}}))
		},
		"delete": func(h harness.Core) error { return errOf(h.DeleteView(ctx, ownerCaller, ops.ViewInput{ID: mine.ID})) },
		"hide":   func(h harness.Core) error { return errOf(h.DeleteView(ctx, ownerCaller, ops.ViewInput{ID: stuckView})) },
		"set_default": func(h harness.Core) error {
			return errOf(h.SetDefaultView(ctx, ownerCaller, ops.ViewInput{ID: mine.ID}))
		},
		"move": func(h harness.Core) error {
			return errOf(h.MoveView(ctx, ownerCaller, ops.ViewMoveInput{ID: mine.ID, Position: 7}))
		},
		"list": func(h harness.Core) error { return errOf(h.ListViews(ctx, ownerCaller)) },
	}
	misses := map[string]bool{"put/delete": true, "put/list": true, "lock/list": true}
	for _, fail := range []string{"lock", "read", "put", "delete"} {
		for name, call := range calls {
			h := harness.NewCore(t, func(p *ops.Ports) { p.Views = brokenViews{p.Views, fail} })
			if err := h.Store.PutView(ctx, mine); err != nil {
				t.Fatal(err)
			}
			reaches := (fail != "delete" || name == "delete") && !misses[fail+"/"+name]
			if err := call(h); reaches != errors.Is(err, errBroken) {
				t.Errorf("%s with %s failing: %v", name, fail, err)
			}
		}
	}
}

// TestSetDefaultClearsTheOldDefaultsMarkOrFails: with a default already set, a failing put while
// clearing it is the call's error.
func TestSetDefaultClearsTheOldDefaultsMarkOrFails(t *testing.T) {
	ctx := context.Background()
	h := harness.NewCore(t, func(p *ops.Ports) { p.Views = brokenViews{p.Views, ""} })
	if _, err := h.SetDefaultView(ctx, ownerCaller, ops.ViewInput{ID: stuckView}); err != nil {
		t.Fatal(err)
	}
	broken := harness.NewCore(t, func(p *ops.Ports) { p.Views = brokenViews{p.Views, "put"} })
	if err := broken.Store.PutView(ctx, viewsByID(t, h)[stuckView]); err != nil {
		t.Fatal(err)
	}
	if _, err := broken.SetDefaultView(ctx, ownerCaller, ops.ViewInput{ID: activeView}); !errors.Is(err, errBroken) {
		t.Errorf("set_default with the old default's put failing: %v", err)
	}
}
