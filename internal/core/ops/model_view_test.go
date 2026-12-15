package ops_test

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strings"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The model's view family (TS-2, W6-03): every view the core must hold, the three built-in ones
// first (SV-4). view.list is any caller's with read.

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
