package ops_test

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strconv"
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

// get reads a task as REST and MCP do (W2-37): the full view with the lists asked for, the
// summary view with its last notes, or the bare read; an unknown key names the closest keys.
func (m *model) get(rt *rapid.T) {
	c := caller(rt)
	ref, want := m.ref(rt)
	view := rapid.SampledFrom([]string{"full", "summary", "bare"}).Draw(rt, "view")
	before := m.written()
	got, err := m.getAs(rt, c, ref, view, want)
	m.nothingWritten(rt, before, "task.get")
	switch {
	case c.ActorID == uuid.Nil:
		refusedWith(rt, "task.get", err, domain.CodeForbidden)
	case want == nil:
		refusedWith(rt, "task.get "+ref, err, domain.CodeNotFound)
		if r, _ := domain.RefusalOf(err); view != "bare" && !slices.Equal(r.Closest, m.closestKeys(ref)) {
			rt.Fatalf("task.get %s named the closest keys %v; want %v", ref, r.Closest, m.closestKeys(ref))
		}
	default:
		if err != nil || !reflect.DeepEqual(got, *want) {
			rt.Fatalf("task.get %s answered %+v (error %v); want %+v", ref, got, err, *want)
		}
	}
}

// getAs reads ref in view and, when the read is answered, holds the summary's notes and the full
// view's links to the model's.
func (m *model) getAs(rt *rapid.T, c domain.Caller, ref, view string, want *domain.Task) (domain.Task, error) {
	ctx := context.Background()
	switch view {
	case "summary":
		s, err := m.h.SummarizeTask(ctx, c, ref)
		if notes := m.lastNotes(want); err == nil && (len(s.Notes) != len(notes) || len(notes) > 0 && !reflect.DeepEqual(s.Notes, notes)) {
			rt.Fatalf("task.get %s, summary, answered the notes %+v; want %+v", ref, s.Notes, notes)
		}
		return s.Task, err
	case "full":
		include := rapid.SampledFrom([][]string{nil, {ops.IncludeAttachments}, {ops.IncludeLinks}, {ops.IncludeComments}}).Draw(rt, "include")
		w, err := m.h.GetTaskWith(ctx, c, ref, include)
		if err == nil && want != nil && slices.Contains(include, ops.IncludeLinks) && len(w.Links) != m.linksOf(want.ID) {
			rt.Fatalf("task.get %s with links answered %d links; the model holds %d", ref, len(w.Links), m.linksOf(want.ID))
		}
		if n := m.commentsOnAsked(want, include); err == nil && (len(w.Comments) != min(n, ops.IncludeMax) || w.MoreComments != (n > ops.IncludeMax)) {
			rt.Fatalf("task.get %s with %v answered %d comments, more %v; the model holds %d", ref, include, len(w.Comments), w.MoreComments, n)
		}
		return w.Task, err
	}
	return m.h.GetTask(ctx, c, ref)
}

// commentsOnAsked is how many comments the model holds on task when include asks for them, else 0.
func (m *model) commentsOnAsked(task *domain.Task, include []string) int {
	if task == nil || !slices.Contains(include, ops.IncludeComments) {
		return 0
	}
	return m.commentsOn(task)
}

// lastNotes are the last ops.SummaryNotes comments of task, oldest first.
func (m *model) lastNotes(task *domain.Task) []domain.Comment {
	if task == nil {
		return nil
	}
	var out []domain.Comment
	for _, cm := range m.comments {
		if cm.TaskID == task.ID {
			out = append(out, cm)
		}
	}
	return out[max(0, len(out)-ops.SummaryNotes):]
}

// linksOf counts the model's links at either end of task, at most ops.IncludeMax.
func (m *model) linksOf(task uuid.UUID) int {
	n := 0
	for _, l := range m.links {
		if l.From == task || l.To == task {
			n++
		}
	}
	return min(n, ops.IncludeMax)
}

// closestKeys is P-20 criterion 2 over the model's tasks: for a reference that is not an id and
// ends in digits, the keys of the ops.ClosestMax tasks whose numbers are nearest, nearest first
// and the lower number on a tie.
func (m *model) closestKeys(ref string) []string {
	digits := ref[strings.LastIndexFunc(ref, func(r rune) bool { return r < '0' || r > '9' })+1:]
	n, err := strconv.ParseInt(digits, 10, 64)
	if _, isID := uuid.Parse(ref); isID == nil || err != nil {
		return nil
	}
	numbers := make([]int64, 0, len(m.tasks))
	for _, t := range m.tasks {
		if t.DeletedAt == nil { // DL-2
			numbers = append(numbers, t.Number)
		}
	}
	distance := func(k int64) int64 { return max(k-n, n-k) }
	slices.SortFunc(numbers, func(a, b int64) int { return cmp.Or(cmp.Compare(distance(a), distance(b)), cmp.Compare(a, b)) })
	var keys []string
	for _, k := range numbers[:min(len(numbers), ops.ClosestMax)] {
		keys = append(keys, domain.TaskKey(domain.DefaultKeyPrefix, k))
	}
	return keys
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
	if a := rapid.SampledFrom(eventActions()).Draw(rt, "action"); a != "" {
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

// eventActions are none, every write of the catalogue and a read, which never has an event.
func eventActions() []string {
	out := []string{"", ops.OpTaskGet}
	for _, e := range ops.Catalogue() {
		if e.Kind == ops.KindWrite {
			out = append(out, e.Name)
		}
	}
	return out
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
