package ops_test

import (
	"context"
	"testing"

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
