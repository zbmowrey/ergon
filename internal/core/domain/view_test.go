package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TestCheckViewSaveRefusesWhatIsNotAView: each rule of view.save's input names its field (07#8).
func TestCheckViewSaveRefusesWhatIsNotAView(t *testing.T) {
	id, zero, one := uuid.New(), int64(0), int64(1)
	for name, c := range map[string]struct {
		in    domain.ViewSave
		field string
	}{
		"no name":           {domain.ViewSave{Kind: domain.ViewList}, "name"},
		"a name of no slug": {domain.ViewSave{Name: "!!", Kind: domain.ViewList}, "name"},
		"a kind of none":    {domain.ViewSave{Name: "a", Kind: "table"}, "kind"},
		"not UTF-8":         {domain.ViewSave{Name: "a", Kind: domain.ViewList, Query: "q=\xff"}, "query"},
		"too long":          {domain.ViewSave{Name: "a", Kind: domain.ViewList, Query: "q=" + strings.Repeat("x", domain.ViewQueryMax)}, "query"},
		"a leading ?":       {domain.ViewSave{Name: "a", Kind: domain.ViewList, Query: "?q=x"}, "query"},
		"no parse":          {domain.ViewSave{Name: "a", Kind: domain.ViewList, Query: "q=%zz"}, "query"},
		"an escaped NUL":    {domain.ViewSave{Name: "a", Kind: domain.ViewList, Query: "q=a%00b"}, "query"},
		"an escaped 0xFF":   {domain.ViewSave{Name: "a", Kind: domain.ViewList, Query: "a%FF=1"}, "query"},
		"an id, no version": {domain.ViewSave{ID: &id, Name: "a", Kind: domain.ViewList}, "expected_version"},
		"a version, no id":  {domain.ViewSave{Name: "a", Kind: domain.ViewList, ExpectedVersion: &one}, "expected_version"},
		"a version under 1": {domain.ViewSave{ID: &id, Name: "a", Kind: domain.ViewList, ExpectedVersion: &zero}, "expected_version"},
	} {
		var refusal *domain.RefusalError
		if err := domain.CheckViewSave(c.in); !errors.As(err, &refusal) || len(refusal.Fields) == 0 || refusal.Fields[0].Field != c.field {
			t.Errorf("%s: %v; want a refusal on %s", name, err, c.field)
		}
	}
	if err := domain.CheckViewSave(domain.ViewSave{Name: "Mine", Kind: domain.ViewBoard, Query: "lane=opus&by=lane"}); err != nil {
		t.Errorf("a good view: %v", err)
	}
}

// TestViewRulesRefuseAMoveBelowZeroAndANameTakenOnReplace: MoveView refuses a negative position,
// ReplaceView a name another view's slug has, and a move to where the view is changes nothing.
func TestViewRulesRefuseAMoveBelowZeroAndANameTakenOnReplace(t *testing.T) {
	at := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	views := domain.BuiltinViews(domain.ViewsBuiltAt())
	if _, _, err := domain.MoveView(views[0], -1, at); err == nil {
		t.Error("a move to -1 was taken")
	}
	if _, changed, err := domain.MoveView(views[0], 0, at); err != nil || changed {
		t.Errorf("a move to the same place: changed %v, %v", changed, err)
	}
	version := int64(1)
	in := domain.ViewSave{ID: &views[0].ID, ExpectedVersion: &version, Name: "all open", Kind: domain.ViewList}
	if _, _, err := domain.ReplaceView(views[0], in, views, at); err == nil {
		t.Error("Stuck renamed to a name All open has")
	}
}

// TestViewRulesWriteEachChangeOnce: a new view goes last in the menu; replacing, hiding, making
// default and unsetting it bump the version only when a field changes; a hidden view is never the
// default; ViewChanges names the fields, and a deleted view's go to null.
func TestViewRulesWriteEachChangeOnce(t *testing.T) {
	at := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	views := domain.BuiltinViews(domain.ViewsBuiltAt())
	mine, err := domain.NewView(domain.ViewSave{Name: "Opus  Board!", Kind: domain.ViewBoard, Query: "lane=opus"}, views, uuid.New(), at)
	if err != nil || mine.Slug != "opus-board" || mine.Position != 3 || mine.Version != 1 {
		t.Fatalf("NewView: %+v, %v", mine, err)
	}
	if _, err = domain.NewView(domain.ViewSave{Name: "STUCK", Kind: domain.ViewList}, views, uuid.New(), at); err == nil {
		t.Error("a new view named as Stuck was taken")
	}
	version, stale := int64(1), int64(2)
	same := domain.ViewSave{ID: &mine.ID, ExpectedVersion: &version, Name: mine.Name, Kind: mine.Kind, Query: mine.Query}
	_, changed, err := domain.ReplaceView(mine, same, views, at)
	same.ExpectedVersion = &stale
	_, _, staleErr := domain.ReplaceView(mine, same, views, at)
	if err != nil || changed || staleErr == nil {
		t.Errorf("a replace that changes nothing: changed %v, %v; at a stale version: %v", changed, err, staleErr)
	}
	viewDefaults(t, mine, at)
}

func viewDefaults(t *testing.T, mine domain.View, at time.Time) {
	t.Helper()
	def, changed, err := domain.MakeDefault(mine, at)
	if err != nil || !changed || !def.IsDefault || def.Version != 2 {
		t.Fatalf("MakeDefault: %+v %v %v", def, changed, err)
	}
	hidden, changed, _ := domain.HideView(def, at)
	if !changed || !hidden.Hidden || hidden.IsDefault {
		t.Errorf("HideView of the default: %+v", hidden)
	}
	if _, _, err = domain.MakeDefault(hidden, at); err == nil {
		t.Error("a hidden view was made the default")
	}
	if cleared, changed := domain.UnsetDefault(def, at); !changed || cleared.IsDefault {
		t.Errorf("UnsetDefault: %+v", cleared)
	}
	if got := domain.ViewChanges(&mine, &def); len(got) != 1 || got[0].Field != "is_default" {
		t.Errorf("changes of MakeDefault: %+v", got)
	}
	if got := domain.ViewChanges(&mine, nil); len(got) != 7 || string(got[0].After) != "null" {
		t.Errorf("changes of a delete: %+v", got)
	}
}
