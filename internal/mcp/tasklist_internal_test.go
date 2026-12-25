package mcp

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

func TestTaskListArgumentsAreRefusedByTheirOwnNames(t *testing.T) {
	for name, in := range map[string]TaskListInput{
		"limit": {Limit: 101}, "fields": {Fields: []string{"nope"}}, "direction": {Direction: "up"},
		"order": {Order: "title"}, "tags": {Tags: []string{"a,,b"}}, "status": {Status: []string{"open"}},
		"flag": {Flag: []string{"late"}}, "holder": {Holder: []string{""}},
	} {
		_, err := listArgs(in)
		if r, ok := domain.RefusalOf(err); !ok || len(r.Fields) != 1 || r.Fields[0].Field != name {
			t.Errorf("%s: %v; want a refusal naming it", name, err)
		}
	}
	a, err := listArgs(TaskListInput{Order: "age_in_status", Direction: "desc"})
	if err != nil || a.Query.Sort != (domain.TaskSort{Key: domain.SortStatusChangedAt}) || a.Limit != listDefault {
		t.Errorf("age_in_status, desc: %+v, %v; want status_changed_at ascending, 20 rows", a, err)
	}
	a, err = listArgs(TaskListInput{Holder: []string{"agent-1"}, Flag: []string{"aging"}, Waiting: new(false)})
	if f := a.Query.Filter; err != nil || !slices.Equal(f.Holders, []string{"agent-1"}) || !slices.Equal(a.FlagCodes, []domain.FlagCode{domain.FlagAging}) || f.WaitingOnOwner == nil || *f.WaitingOnOwner {
		t.Errorf("holder, flag, waiting_on_owner false: %+v, %v", a, err)
	}
}

// TestTaskListEndsAPageEarlyAt32KB (05#9): the rows stop before 32 KB, truncated, with the cursor
// after the last row sent.
func TestTaskListEndsAPageEarlyAt32KB(t *testing.T) {
	long := strings.Repeat("x", 20<<10)
	var tasks []domain.Task
	for n := range int64(3) {
		tasks = append(tasks, domain.Task{Number: n + 1, Description: &long, Ordinal: "aV", Priority: domain.PriorityNormal, Tags: []string{}})
	}
	page := ops.TaskPage{Tasks: tasks, Sort: domain.TaskSort{Key: domain.SortNumber}, QueryID: "q"}
	got := listPage(page, []string{"description"})
	p, err := page.Sort.ParseCursor(got.NextCursor, "q")
	if len(got.Items) != 1 || !got.Truncated || err != nil || p.Number != 1 {
		t.Errorf("%d rows, truncated %v, cursor at %+v (%v); want 1 row, truncated, after task 1", len(got.Items), got.Truncated, p, errors.Unwrap(err))
	}
}
