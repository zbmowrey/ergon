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

// viewActions are the view family's steps of the property model.
func (m *model) viewActions() map[string]func(*rapid.T) {
	return map[string]func(*rapid.T){
		ops.OpViewSave: m.viewSave, ops.OpViewDelete: m.viewDelete, ops.OpViewSetDefault: m.viewSetDefault,
		ops.OpViewMove: m.viewMove, ops.OpViewList: m.viewList,
	}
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

func (m *model) viewDelete(rt *rapid.T) {
	c := viewCaller(rt)
	id := m.viewID(rt)
	pre := m.written()
	got, err := m.h.DeleteView(context.Background(), c, ops.ViewInput{ID: id})
	code := m.admits(rt, c, domain.CapAdmin)
	i := m.viewAt(id)
	if code == "" && i < 0 {
		code = domain.CodeNotFound
	}
	if code != "" {
		refusedWith(rt, "view.delete", err, code)
		m.nothingWritten(rt, pre, "a refused view.delete")
		return
	}
	before := m.views[i]
	if !before.Builtin {
		if err != nil || !reflect.DeepEqual(got, ops.ViewDeleted{View: before}) {
			rt.Fatalf("view.delete answered %+v (error %v); want %+v", got, err, before)
		}
		m.oneEvent(rt, pre, ops.OpViewDelete, domain.EntityView)
		m.views = slices.Delete(m.views, i, i+1)
		return
	}
	want, changed, _ := domain.HideView(before, m.h.Clock.Now())
	switch {
	case err != nil || !reflect.DeepEqual(got, ops.ViewDeleted{View: want, Hidden: true}):
		rt.Fatalf("view.delete of a built-in view answered %+v (error %v); want it hidden (SV-4)", got, err)
	case !changed:
		m.nothingWritten(rt, pre, "hiding a hidden view")
	default:
		m.oneEvent(rt, pre, ops.OpViewDelete, domain.EntityView)
		m.views[i] = want
	}
}

func (m *model) viewSetDefault(rt *rapid.T) {
	c := viewCaller(rt)
	id := m.viewID(rt)
	pre := m.written()
	got, err := m.h.SetDefaultView(context.Background(), c, ops.ViewInput{ID: id})
	code := m.admits(rt, c, domain.CapAdmin)
	i := m.viewAt(id)
	if code == "" && i < 0 {
		code = domain.CodeNotFound
	}
	now := m.h.Clock.Now()
	var want domain.View
	changed := false
	if code == "" {
		var refusal error
		want, changed, refusal = domain.MakeDefault(m.views[i], now)
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "view.set_default", err, code)
		m.nothingWritten(rt, pre, "a refused view.set_default")
	case err != nil || !reflect.DeepEqual(got, want):
		rt.Fatalf("view.set_default answered %+v (error %v); want %+v", got, err, want)
	case !changed:
		m.nothingWritten(rt, pre, "making the default view the default")
	default:
		n := 1
		for j, v := range m.views {
			if v.IsDefault && j != i {
				m.views[j], _ = domain.UnsetDefault(v, now)
				n++
			}
		}
		m.viewEvents(rt, pre, n, ops.OpViewSetDefault)
		m.views[i] = want
	}
}

func (m *model) viewMove(rt *rapid.T) {
	c := viewCaller(rt)
	id := m.viewID(rt)
	position := rapid.SampledFrom([]int64{0, 1, 2, 7, -1}).Draw(rt, "position")
	pre := m.written()
	got, err := m.h.MoveView(context.Background(), c, ops.ViewMoveInput{ID: id, Position: position})
	code := m.admits(rt, c, domain.CapAdmin)
	if code == "" && position < 0 {
		code = domain.CodeValidationFailed
	}
	i := m.viewAt(id)
	if code == "" && i < 0 {
		code = domain.CodeNotFound
	}
	if code != "" {
		refusedWith(rt, "view.move", err, code)
		m.nothingWritten(rt, pre, "a refused view.move")
		return
	}
	want, changed, _ := domain.MoveView(m.views[i], position, m.h.Clock.Now())
	switch {
	case err != nil || !reflect.DeepEqual(got, want):
		rt.Fatalf("view.move answered %+v (error %v); want %+v", got, err, want)
	case !changed:
		m.nothingWritten(rt, pre, "a view.move to where it is")
	default:
		m.oneEvent(rt, pre, ops.OpViewMove, domain.EntityView)
		m.views[i] = want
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

// events_ is oneEvent for a change of n rows: n events and n signals, each about a view.
func (m *model) viewEvents(rt *rapid.T, before written, n int, action string) {
	after := m.written()
	if after.events != before.events+int64(n) || after.signals != before.signals+int64(n) || after.tasks != before.tasks {
		rt.Fatalf("%s wrote %d events and %d signals; want %d of each", action, after.events-before.events, after.signals-before.signals, n)
	}
	for range n {
		m.events = append(m.events, modelEvent{action: action, entity: domain.EntityView})
	}
}
