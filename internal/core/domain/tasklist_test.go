package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

var listAt = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

// listTask is task n with the given status, priority and ordinal, created n minutes after listAt.
func listTask(n int64, s domain.Status, p domain.Priority, ordinal string) domain.Task {
	created := listAt.Add(time.Duration(n) * time.Minute)
	return domain.Task{
		ID: uuid.New(), Number: n, Status: s, Priority: p, Ordinal: ordinal, Type: domain.TypeTask, Tags: []string{},
		CreatedAt: created, UpdatedAt: created, StatusChangedAt: created,
	}
}

func numbers(tasks []domain.Task) []int64 {
	out := make([]int64, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, t.Number)
	}
	return out
}

func TestTaskFilterRelationsMatch(t *testing.T) {
	f := domain.TaskFilter{Holders: []string{"a"}, WaitingOnOwner: new(true)}
	if !f.RelationsMatch(domain.StatusNeedsOwner, "a", false) || !f.RelationsMatch(domain.StatusReady, "a", true) ||
		f.RelationsMatch(domain.StatusNeedsOwner, "b", false) || f.RelationsMatch(domain.StatusReady, "a", false) {
		t.Error("want the tasks a holds that wait on the owner, by status or by an open question, and no other")
	}
}

func TestTaskFilterMatchesEachFilter(t *testing.T) {
	parent, other := uuid.New(), uuid.New()
	lane, due := "build", listAt.Add(time.Hour)
	task := listTask(1, domain.StatusReady, domain.PriorityHigh, "aV")
	task.Lane, task.ParentID, task.DueAt, task.Tags = &lane, &parent, &due, []string{"a", "b"}
	closed := listTask(2, domain.StatusDone, domain.PriorityLow, "aV")
	deleted := listAt
	gone := listTask(3, domain.StatusDropped, domain.PriorityLow, "aW")
	gone.DeletedAt = &deleted
	for _, c := range []struct {
		name string
		f    domain.TaskFilter
		want []int64
	}{
		{"open tasks by default", domain.TaskFilter{}, []int64{1}},
		{"closed ones on request", domain.TaskFilter{IncludeClosed: true}, []int64{1, 2}},
		{"a closed status named", domain.TaskFilter{Statuses: []domain.Status{domain.StatusDone}}, []int64{2}},
		{"deleted only", domain.TaskFilter{Deleted: domain.DeletedOnly, IncludeClosed: true}, []int64{3}},
		{"deleted included", domain.TaskFilter{Deleted: domain.DeletedInclude, IncludeClosed: true}, []int64{1, 2, 3}},
		{"any of the priorities", domain.TaskFilter{Priorities: []domain.Priority{domain.PriorityHigh, domain.PriorityUrgent}, IncludeClosed: true}, []int64{1}},
		{"a lane: null matches none", domain.TaskFilter{Lanes: []string{"build"}, IncludeClosed: true}, []int64{1}},
		{"every tag", domain.TaskFilter{Tags: []string{"a", "b"}}, []int64{1}},
		{"every tag, one missing", domain.TaskFilter{Tags: []string{"a", "c"}}, nil},
		{"any tag", domain.TaskFilter{AnyTags: []string{"c", "b"}}, []int64{1}},
		{"the parent", domain.TaskFilter{Parent: &parent}, []int64{1}},
		{"another parent", domain.TaskFilter{Parent: &other}, nil},
		{"top level", domain.TaskFilter{TopLevel: true, IncludeClosed: true}, []int64{2}},
		{"created after, exclusive", domain.TaskFilter{CreatedAfter: new(listAt.Add(time.Minute)), IncludeClosed: true}, []int64{2}},
		{"created before, exclusive", domain.TaskFilter{CreatedBefore: new(listAt.Add(2 * time.Minute)), IncludeClosed: true}, []int64{1}},
		{"due before: null matches none", domain.TaskFilter{DueBefore: new(listAt.Add(2 * time.Hour)), IncludeClosed: true}, []int64{1}},
		{"closed after: null matches none", domain.TaskFilter{ClosedAfter: &listAt, IncludeClosed: true}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []int64
			for _, task := range []domain.Task{task, closed, gone} {
				if c.f.Matches(task) {
					got = append(got, task.Number)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("matched %v; want %v", got, c.want)
			}
		})
	}
}

// TestListTasksFollowsTheOneOrderAndPages: priority first, then ordinal byte by byte, then number;
// a page after a position continues there, in either direction.
func TestListTasksFollowsTheOneOrderAndPages(t *testing.T) {
	due := listAt
	tasks := []domain.Task{
		listTask(1, domain.StatusReady, domain.PriorityLow, "aV"), listTask(2, domain.StatusReady, domain.PriorityUrgent, "aW"),
		listTask(3, domain.StatusInbox, domain.PriorityUrgent, "aV"), listTask(4, domain.StatusInbox, domain.PriorityUrgent, "aV"),
		listTask(5, domain.StatusInbox, domain.PriorityNormal, "Z"),
	}
	tasks[1].DueAt = &due
	for _, c := range []struct {
		sort string
		want []int64
	}{
		{"", []int64{3, 4, 2, 5, 1}},
		{"-order", []int64{1, 5, 2, 4, 3}},
		{"number", []int64{1, 2, 3, 4, 5}},
		{"-created_at", []int64{5, 4, 3, 2, 1}},
		{"due_at", []int64{2, 1, 3, 4, 5}},
		{"-due_at", []int64{5, 4, 3, 1, 2}},
	} {
		s, ok := domain.ParseSort(c.sort)
		if !ok {
			t.Fatalf("ParseSort(%q) refused it", c.sort)
		}
		q := domain.TaskQuery{Sort: s}
		if got := numbers(domain.ListTasks(tasks, q, nil, 10)); !slices.Equal(got, c.want) {
			t.Errorf("sort %q: %v; want %v", c.sort, got, c.want)
		}
		var paged []int64
		var from *domain.Position
		for range 5 {
			page := domain.ListTasks(tasks, q, from, 2)
			if len(page) == 0 {
				break
			}
			paged = append(paged, numbers(page)...)
			from = new(s.PositionOf(page[len(page)-1]))
		}
		if !slices.Equal(paged, c.want) {
			t.Errorf("sort %q paged by 2: %v; want %v", c.sort, paged, c.want)
		}
	}
	if _, ok := domain.ParseSort("-title"); ok {
		t.Error("ParseSort took a key 04#7.3 does not list")
	}
}
