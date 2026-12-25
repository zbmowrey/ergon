package ops_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestListTasksResolvesItsReferences: a parent by key, a filer by handle; one that names nothing
// lists nothing. A page that leaves tasks out ends in a cursor to them.
func TestListTasksResolvesItsReferences(t *testing.T) {
	h := harness.NewCore(t)
	parent, _ := create(t, h, "", domain.Input{"title": "Parent"})
	for range 2 {
		if _, err := create(t, h, "", domain.Input{"title": "Child", "parent_id": parent.ID}); err != nil {
			t.Fatal(err)
		}
	}
	ref := func(s string) *string { return &s }
	for _, c := range []struct {
		in   ops.TaskList
		want int
	}{
		{ops.TaskList{Parent: ref("ERG-1")}, 2},
		{ops.TaskList{Parent: ref("ERG-9")}, 0},
		{ops.TaskList{CreatedBy: ref(harness.Agent(0).Handle)}, 3},
		{ops.TaskList{CreatedBy: ref("nobody")}, 0},
	} {
		page, err := h.ListTasks(context.Background(), filer, c.in)
		if err != nil || len(page.Tasks) != c.want || page.NextCursor() != "" {
			t.Errorf("%+v listed %d tasks, cursor %q, %v; want %d", c.in, len(page.Tasks), page.NextCursor(), err, c.want)
		}
	}
	page, _ := h.ListTasks(context.Background(), filer, ops.TaskList{Limit: 1, QueryID: "q"})
	if p, err := page.Sort.ParseCursor(page.NextCursor(), "q"); err != nil || p.Number != page.Tasks[0].Number {
		t.Errorf("the first page's cursor is %+v, %v", p, err)
	}
}

// listed are the keys of every task of the list, read page by page.
func (r *queueRig) listed(in ops.TaskList) []string {
	r.t.Helper()
	var got []string
	for {
		page, err := r.h.ListTasks(r.ctx, r.one, in)
		if err != nil {
			r.t.Fatalf("list %+v: %v", in, err)
		}
		for _, tk := range page.Tasks {
			got = append(got, tk.Key)
			in.After = new(page.Sort.PositionOf(tk))
		}
		if !page.More {
			return got
		}
	}
}

// TestListTasksByHolderFlagAndWaitingOnOwner (04#7.2): each filter alone and combined, over a stalled
// claim with a question open, a claim that beats and a task nobody holds.
func TestListTasksByHolderFlagAndWaitingOnOwner(t *testing.T) {
	r := newQueueRig(t)
	quiet := r.ready("quiet", "opus", domain.PriorityHigh)
	busy := r.ready("busy", "sonnet", domain.PriorityNormal)
	idle := r.ready("idle", "sonnet", domain.PriorityLow)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	b := r.claim(r.two, ops.QueueClaim{Lane: new("sonnet")})
	if _, err := r.h.AskQuestion(r.ctx, r.one, ops.QuestionAsk{Task: quiet.Key, Attempt: new(a.Attempt.Attempt.ID.String()), Question: domain.QuestionInput{Body: new("Which way?"), Blocking: new(false)}}); err != nil {
		t.Fatal(err)
	}
	r.h.Clock.Advance(14 * time.Minute)
	if _, err := r.beat(r.two, *b.Attempt); err != nil {
		t.Fatal(err)
	}
	one, two := harness.Agent(1).Handle, harness.Agent(2).Handle
	late, unstarted := domain.FlagHeartbeatLate, domain.FlagNotStarted
	for name, c := range map[string]struct {
		f     domain.TaskFilter
		flags []domain.FlagCode
		want  []string
	}{
		"holder":                {domain.TaskFilter{Holders: []string{two}}, nil, []string{busy.Key}},
		"waiting":               {domain.TaskFilter{WaitingOnOwner: new(true)}, nil, []string{quiet.Key}},
		"not waiting":           {domain.TaskFilter{WaitingOnOwner: new(false)}, nil, []string{busy.Key, idle.Key}},
		"flag":                  {domain.TaskFilter{}, []domain.FlagCode{late}, []string{quiet.Key}},
		"any of the flags":      {domain.TaskFilter{}, []domain.FlagCode{late, unstarted}, []string{quiet.Key, busy.Key}},
		"a flag nothing raises": {domain.TaskFilter{}, []domain.FlagCode{domain.FlagOverdue}, nil},
		"all three":             {domain.TaskFilter{Holders: []string{one, two}, WaitingOnOwner: new(true)}, []domain.FlagCode{late, unstarted}, []string{quiet.Key}},
		"all three, none":       {domain.TaskFilter{Holders: []string{two}, WaitingOnOwner: new(true)}, []domain.FlagCode{unstarted}, nil},
	} {
		in := ops.TaskList{Query: domain.TaskQuery{Filter: c.f}, FlagCodes: c.flags, Limit: 1}
		if got := r.listed(in); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v; want %v", name, got, c.want)
		}
	}
	in := ops.TaskList{FlagCodes: []domain.FlagCode{late}, Attention: []domain.Attention{domain.AttentionSlow}}
	if page, err := r.h.ListTasks(r.ctx, r.one, in); err != nil || len(page.Tasks) != 0 {
		t.Errorf("a stuck task's flag with attention slow: %d tasks, %v; want none", len(page.Tasks), err)
	}
}

// TestListTasksDeletedNeedsAdmin is DL-2: include and only are an admin's.
func TestListTasksDeletedNeedsAdmin(t *testing.T) {
	h := harness.NewCore(t)
	admin := harness.Agent(5)
	admin.Capabilities = append(admin.Capabilities, domain.CapAdmin)
	if err := h.Store.PutActor(context.Background(), admin); err != nil {
		t.Fatal(err)
	}
	owner := domain.Caller{ActorID: admin.ID, Surface: domain.SurfaceAPI, RequestID: "r"}
	reader := owner
	reader.Scopes = []domain.Capability{domain.CapRead}
	for _, d := range []domain.Deleted{domain.DeletedInclude, domain.DeletedOnly} {
		q := domain.TaskQuery{Filter: domain.TaskFilter{Deleted: d}, Sort: domain.TaskSort{Key: domain.SortOrder}}
		_, err := h.ListTasks(context.Background(), reader, ops.TaskList{Query: q})
		if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeForbidden || r.Capability != domain.CapAdmin {
			t.Errorf("deleted=%s without admin: %v; want forbidden naming admin", d, err)
		}
		if _, err := h.ListTasks(context.Background(), owner, ops.TaskList{Query: q}); err != nil {
			t.Errorf("deleted=%s by an admin: %v", d, err)
		}
	}
}
