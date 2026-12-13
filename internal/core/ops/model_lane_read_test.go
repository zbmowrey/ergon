package ops_test

import (
	"context"
	"reflect"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The model's lanes (TS-2, W2-13): by key, starting with the built-in lane any.

func (m *model) lanesKnown(*rapid.T) map[string]domain.Lane { return m.lanes }

func (m *model) laneList(rt *rapid.T) {
	c := caller(rt)
	all := rapid.Bool().Draw(rt, "include archived")
	known := m.lanesKnown(rt)
	before := m.written()
	got, err := m.h.ListLanes(context.Background(), c, all)
	m.nothingWritten(rt, before, "lane.list")
	if c.ActorID == uuid.Nil {
		refusedWith(rt, "lane.list", err, domain.CodeForbidden)
		return
	}
	n := 0
	for _, l := range known {
		if all || l.ArchivedAt == nil {
			n++
		}
	}
	if err != nil || len(got) != n {
		rt.Fatalf("lane.list answered %d lanes (error %v); want %d", len(got), err, n)
	}
	for i, l := range got {
		if !reflect.DeepEqual(l, known[l.Key]) || (i > 0 && got[i-1].Position > l.Position) {
			rt.Fatalf("lane.list's lane %d is %+v; want %+v, by position", i, l, known[l.Key])
		}
	}
}
