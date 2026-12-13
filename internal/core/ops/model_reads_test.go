package ops_test

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// The model's reads (TS-2, W2-41): each read is answered from the model, and writes nothing.

// ref draws a reference to a filed task (its id, its key, its key in lower case) or to none; it
// returns the task it names, or nil.
func (m *model) ref(rt *rapid.T) (string, *domain.Task) {
	if len(m.tasks) == 0 || rapid.IntRange(0, 4).Draw(rt, "unknown") == 0 {
		return rapid.SampledFrom([]string{"ERG-99999", "ERG-0", "nope", harness.CountingID(99999).String()}).Draw(rt, "ref"), nil
	}
	t := m.tasks[rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")]
	return rapid.SampledFrom([]string{t.ID.String(), t.Key, strings.ToLower(t.Key)}).Draw(rt, "ref"), &t
}

func (m *model) get(rt *rapid.T) {
	c := caller(rt)
	ref, want := m.ref(rt)
	before := m.written()
	got, err := m.h.GetTask(context.Background(), c, ref)
	m.nothingWritten(rt, before, "task.get")
	switch {
	case c.ActorID == uuid.Nil:
		refusedWith(rt, "task.get", err, domain.CodeForbidden)
	case want == nil:
		refusedWith(rt, "task.get "+ref, err, domain.CodeNotFound)
	default:
		if err != nil || !reflect.DeepEqual(got, *want) {
			rt.Fatalf("task.get %s answered %+v (error %v); want %+v", ref, got, err, *want)
		}
	}
}

func page(rt *rapid.T, events int) ops.Page {
	return ops.Page{
		After: int64(rapid.IntRange(-1, events+1).Draw(rt, "after")),
		Limit: rapid.SampledFrom([]int{0, 1, 2, 3, ops.PageMax, ops.PageMax + 1, -1}).Draw(rt, "limit"),
	}
}

func (m *model) history(rt *rapid.T) {
	c, p := caller(rt), page(rt, len(m.events))
	ref, want := m.ref(rt)
	before := m.written()
	got, err := m.h.TaskHistory(context.Background(), c, ref, p)
	m.nothingWritten(rt, before, "task.history")
	q := pageQuery{what: "task.history", c: c, f: ops.EventFilter{Page: p}, unknown: want == nil}
	if want != nil {
		q.f.Task = &ref
	}
	m.samePage(rt, q, got, err)
}

func (m *model) list(rt *rapid.T) {
	c, f := caller(rt), ops.EventFilter{Page: page(rt, len(m.events))}
	var want *domain.Task
	if rapid.Bool().Draw(rt, "by task") {
		ref, w := m.ref(rt)
		f.Task, want = &ref, w
	}
	if a := rapid.SampledFrom([]string{"", ops.OpTaskCreate, ops.OpTaskGet}).Draw(rt, "action"); a != "" {
		f.Action = &a
	}
	if e := domain.Entity(rapid.SampledFrom([]string{"", "task", "comment", "nope"}).Draw(rt, "entity")); e != "" {
		f.Entity = &e
	}
	before := m.written()
	got, err := m.h.ListEvents(context.Background(), c, f)
	m.nothingWritten(rt, before, "event.list")
	m.samePage(rt, pageQuery{what: "event.list", c: c, f: f, unknown: f.Task != nil && want == nil}, got, err)
}

func badPage(p ops.Page) bool { return p.After < 0 || p.Limit < 0 || p.Limit > ops.PageMax }

// pageQuery is a read of a page of events: by whom, the filter, and whether it names a task that
// does not exist.
type pageQuery struct {
	what    string
	c       domain.Caller
	f       ops.EventFilter
	unknown bool
}

// samePage holds a page of events to the model's: refused in the pipeline's order, else the
// events after the cursor that match, at most the limit, in seq order.
func (m *model) samePage(rt *rapid.T, q pageQuery, got ops.EventPage, err error) {
	what, c, f := q.what, q.c, q.f
	switch {
	case c.ActorID == uuid.Nil:
		refusedWith(rt, what, err, domain.CodeForbidden)
		return
	case badPage(f.Page) || f.Entity != nil && *f.Entity == "nope":
		refusedWith(rt, what, err, domain.CodeValidationFailed)
		return
	case q.unknown:
		refusedWith(rt, what, err, domain.CodeNotFound)
		return
	case err != nil:
		rt.Fatalf("%s %+v was refused: %v", what, f, err)
	}
	want, more := m.expectPage(f)
	seqs := make([]int64, 0, len(got.Events))
	for _, e := range got.Events {
		seqs = append(seqs, e.Seq)
	}
	if !slices.Equal(seqs, want) || got.More != more || got.HighWaterSeq != int64(len(m.events)) {
		rt.Fatalf("%s %+v answered seqs %v, more %v, high water %d; want %v, %v, %d", what, f, seqs, got.More, got.HighWaterSeq, want, more, len(m.events))
	}
}

// expectPage is the model's answer to a page that is not refused: the seqs after the cursor that
// match the filter, at most the limit, and whether more were left out.
func (m *model) expectPage(f ops.EventFilter) ([]int64, bool) {
	var task *uuid.UUID
	if f.Task != nil {
		id := m.tasks[slices.IndexFunc(m.tasks, func(t domain.Task) bool {
			return *f.Task == t.ID.String() || strings.EqualFold(*f.Task, t.Key)
		})].ID
		task = &id
	}
	var want []int64
	for i, e := range m.events {
		if seq := int64(i + 1); seq > f.After && (task == nil || e.task == *task) &&
			(f.Action == nil || *f.Action == e.action) && (f.Entity == nil || *f.Entity == e.entity) {
			want = append(want, seq)
		}
	}
	limit := cmpOr(f.Limit, ops.PageDefault)
	return want[:min(len(want), limit)], len(want) > limit
}

func cmpOr(v, otherwise int) int {
	if v == 0 {
		return otherwise
	}
	return v
}
