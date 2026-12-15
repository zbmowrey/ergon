package ops_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Saved views at the core (roadmap row W6-03, 07#8): save, replace, delete, make default and move.

var (
	stuckView  = uuid.MustParse("00000000-0000-4000-8000-000000000201")
	activeView = uuid.MustParse("00000000-0000-4000-8000-000000000202")
)

func saveView(t *testing.T, h harness.Core, in domain.ViewSave) ops.ViewSaved {
	t.Helper()
	got, err := h.SaveView(context.Background(), ownerCaller, ops.ViewSaveInput{View: in})
	if err != nil {
		t.Fatalf("view.save %q: %v", in.Name, err)
	}
	return got
}

func viewsByID(t *testing.T, h harness.Core) map[uuid.UUID]domain.View {
	t.Helper()
	all, err := h.ListViews(context.Background(), ownerCaller)
	if err != nil {
		t.Fatalf("view.list: %v", err)
	}
	out := map[uuid.UUID]domain.View{}
	for _, v := range all {
		out[v.ID] = v
	}
	return out
}

// TestO12_AC2_ChangeOrDeleteLeavesOtherViewsUnchanged: replacing a view at the version read, or
// deleting it, takes effect, and every other view reads as before.
func TestO12_AC2_ChangeOrDeleteLeavesOtherViewsUnchanged(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	mine := saveView(t, h, domain.ViewSave{Name: "Opus board", Kind: domain.ViewBoard, Query: "lane=opus"}).View
	other := saveView(t, h, domain.ViewSave{Name: "Mine", Kind: domain.ViewList, Query: "sort=-updated_at"}).View
	before := viewsByID(t, h)

	version := mine.Version
	changed := saveView(t, h, domain.ViewSave{ID: &mine.ID, ExpectedVersion: &version, Name: "Opus board", Kind: domain.ViewBoard, Query: "lane=opus&priority=high"})
	if changed.Created || changed.View.Query != "lane=opus&priority=high" || changed.View.Version != version+1 {
		t.Fatalf("replace answered %+v; want the new query at version %d", changed, version+1)
	}
	if _, err := h.SaveView(ctx, ownerCaller, ops.ViewSaveInput{View: domain.ViewSave{ID: &mine.ID, ExpectedVersion: &version, Name: "x", Kind: domain.ViewList}}); !isCode(err, domain.CodeVersionConflict) {
		t.Errorf("a replace at a stale version: %v; want version_conflict", err)
	}
	if _, err := h.DeleteView(ctx, ownerCaller, ops.ViewInput{ID: mine.ID}); err != nil {
		t.Fatalf("view.delete: %v", err)
	}
	after := viewsByID(t, h)
	if _, ok := after[mine.ID]; ok {
		t.Errorf("the deleted view is still listed")
	}
	delete(before, mine.ID)
	if !reflect.DeepEqual(after, before) {
		t.Errorf("the other views changed:\n got %+v\nwant %+v", after, before)
	}
	if after[other.ID] != other {
		t.Errorf("Mine is %+v; want %+v", after[other.ID], other)
	}
}

// TestO12_AC4_ANameInUseIsRefusedDuplicate: a new view under a name in use (any case, any
// punctuation that makes the same address) is refused duplicate on the name, and nothing is written.
func TestO12_AC4_ANameInUseIsRefusedDuplicate(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	saveView(t, h, domain.ViewSave{Name: "Opus board", Kind: domain.ViewBoard})
	high, _ := h.Store.HighWaterSeq(ctx)
	for _, name := range []string{"Opus board", "opus BOARD", "Opus  board!", "Stuck"} {
		_, err := h.SaveView(ctx, ownerCaller, ops.ViewSaveInput{View: domain.ViewSave{Name: name, Kind: domain.ViewList}})
		var refusal *domain.RefusalError
		if !isCode(err, domain.CodeDuplicate) || !errors.As(err, &refusal) || refusal.Entity != domain.EntityView {
			t.Errorf("%q: %v; want duplicate on a view", name, err)
		}
	}
	if now, _ := h.Store.HighWaterSeq(ctx); now != high {
		t.Errorf("refused saves wrote %d events", now-high)
	}
}

// TestO19_AC2_ASavedViewKeepsItsQueryExactly: the query string comes back byte for byte, order,
// repeats and escapes included, and one that names a tag that does not exist is kept too (SV-2).
func TestO19_AC2_ASavedViewKeepsItsQueryExactly(t *testing.T) {
	h := harness.NewCore(t)
	for _, q := range []string{"tag=gone&tag=b%20c&sort=-updated_at&task=ERG-7", "by=lane&status=claimed,in_progress", "q=hello+world%21"} {
		saved := saveView(t, h, domain.ViewSave{Name: "v " + q[:5], Kind: domain.ViewList, Query: q}).View
		if got := viewsByID(t, h)[saved.ID].Query; got != q {
			t.Errorf("query %q came back as %q", q, got)
		}
	}
}

// TestSV4_BuiltInViewsAreHiddenNeverDeleted: deleting a built-in view hides it, and a hidden view
// cannot be the default; set_default moves the mark.
func TestSV4_BuiltInViewsAreHiddenNeverDeleted(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if got, err := h.SetDefaultView(ctx, ownerCaller, ops.ViewInput{ID: stuckView}); err != nil || !got.IsDefault {
		t.Fatalf("set_default Stuck: %+v, %v", got, err)
	}
	if got, err := h.SetDefaultView(ctx, ownerCaller, ops.ViewInput{ID: activeView}); err != nil || !got.IsDefault {
		t.Fatalf("set_default Active: %+v, %v", got, err)
	}
	if viewsByID(t, h)[stuckView].IsDefault {
		t.Errorf("Stuck is still the default after Active took it")
	}
	got, err := h.DeleteView(ctx, ownerCaller, ops.ViewInput{ID: activeView})
	if err != nil || !got.Hidden || !got.View.Hidden || got.View.IsDefault {
		t.Fatalf("deleting Active: %+v, %v; want it hidden and no longer the default", got, err)
	}
	views := viewsByID(t, h)
	if len(views) != 3 || !views[activeView].Hidden || !views[activeView].Builtin {
		t.Errorf("views after deleting a built-in one: %+v", views)
	}
	if _, err := h.SetDefaultView(ctx, ownerCaller, ops.ViewInput{ID: activeView}); !isCode(err, domain.CodeValidationFailed) {
		t.Errorf("a hidden view as default: %v; want validation_failed", err)
	}
}

// TestViewMoveChangesOnlyTheMovedView: view.move sets one view's position and no other view's;
// deleting no view is refused not_found.
func TestViewMoveChangesOnlyTheMovedView(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	before := viewsByID(t, h)
	moved, err := h.MoveView(ctx, ownerCaller, ops.ViewMoveInput{ID: stuckView, Position: 9})
	if err != nil || moved.Position != 9 {
		t.Fatalf("view.move: %+v, %v", moved, err)
	}
	after := viewsByID(t, h)
	delete(before, stuckView)
	delete(after, stuckView)
	if !reflect.DeepEqual(after, before) {
		t.Errorf("moving Stuck changed the others")
	}
	if _, err := h.DeleteView(ctx, ownerCaller, ops.ViewInput{ID: uuid.New()}); !isCode(err, domain.CodeNotFound) {
		t.Errorf("deleting no view: %v; want not_found", err)
	}
}
