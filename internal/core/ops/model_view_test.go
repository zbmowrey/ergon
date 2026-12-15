package ops_test

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's view family (TS-2, W6-03): every view the core must hold, the three built-in ones
// first (SV-4). A write is the owner's or an actor's on the dashboard; view.list is any caller's.

func viewCaller(rt *rapid.T) domain.Caller {
	c := setupCaller(rt)
	c.Surface = domain.SurfaceUI
	return c
}

// viewID is a view the model holds, or now and then one it does not.
func (m *model) viewID(rt *rapid.T) uuid.UUID {
	if len(m.views) == 0 || rapid.IntRange(0, 5).Draw(rt, "a known view") == 0 {
		return uuid.MustParse("00000000-0000-4000-8000-0000000002ff")
	}
	return m.views[rapid.IntRange(0, len(m.views)-1).Draw(rt, "view")].ID
}

func (m *model) viewAt(id uuid.UUID) int {
	return slices.IndexFunc(m.views, func(v domain.View) bool { return v.ID == id })
}

func (m *model) viewSave(rt *rapid.T) {
	c := viewCaller(rt)
	in := domain.ViewSave{
		Name:   rapid.SampledFrom([]string{"Mine", "mine!", "Stuck", "Opus board", " ", strings.Repeat("v", 81)}).Draw(rt, "name"),
		Kind:   rapid.SampledFrom([]domain.ViewKind{domain.ViewList, domain.ViewBoard, domain.ViewFlow, "table"}).Draw(rt, "kind"),
		Query:  rapid.SampledFrom([]string{"", "lane=opus&sort=-updated_at", "?lane=opus", "a=%zz"}).Draw(rt, "query"),
		Hidden: rapid.IntRange(0, 4).Draw(rt, "hidden") == 0,
	}
	var before *domain.View
	if rapid.Bool().Draw(rt, "replace") {
		id := m.viewID(rt)
		in.ID = &id
		version := int64(1)
		if i := m.viewAt(id); i >= 0 {
			before = &m.views[i]
			version = before.Version + int64(rapid.IntRange(0, 3).Draw(rt, "stale")/3)
		}
		in.ExpectedVersion = &version
	}
	pre := m.written()
	got, err := m.h.SaveView(context.Background(), c, ops.ViewSaveInput{View: in})
	code := m.admits(rt, c, domain.CapAdmin)
	if code == "" {
		code = codeOf(domain.CheckViewSave(in))
	}
	if code == "" && in.ID != nil && before == nil {
		code = domain.CodeNotFound
	}
	now := m.h.Clock.Now()
	var want domain.View
	changed := true
	if code == "" {
		var refusal error
		if before == nil {
			want, refusal = domain.NewView(in, m.views, got.View.ID, now)
		} else {
			want, changed, refusal = domain.ReplaceView(*before, in, m.views, now)
		}
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "view.save", err, code)
		m.nothingWritten(rt, pre, "a refused view.save")
	case err != nil || !reflect.DeepEqual(got.View, want) || got.Created != (before == nil):
		rt.Fatalf("view.save answered %+v (error %v); want %+v", got, err, want)
	case !changed:
		m.nothingWritten(rt, pre, "a view.save that changes nothing")
	default:
		m.oneEvent(rt, pre, ops.OpViewSave, domain.EntityView)
		if before == nil {
			m.views = append(m.views, want)
		} else {
			*before = want
		}
	}
}

func (m *model) viewList(rt *rapid.T) {
	c := caller(rt)
	pre := m.written()
	got, err := m.h.ListViews(context.Background(), c)
	m.nothingWritten(rt, pre, "view.list")
	if code := m.admits(rt, c, domain.CapRead); code != "" {
		refusedWith(rt, "view.list", err, code)
		return
	}
	want := slices.Clone(m.views)
	slices.SortFunc(want, func(a, b domain.View) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.Name, b.Name), slices.Compare(a.ID[:], b.ID[:]))
	})
	if err != nil || !reflect.DeepEqual(got, want) {
		rt.Fatalf("view.list answered %+v (error %v); want %+v", got, err, want)
	}
}
