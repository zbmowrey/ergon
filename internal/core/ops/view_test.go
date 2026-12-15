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

// Saved views at the core (roadmap row W6-03, 07#8): save and replace.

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
