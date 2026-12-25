package storetest

import (
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var taskListCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"TaskListAgreesWithTheDomainOnGeneratedTasks", taskListAgrees},
	{"TaskListRoundTripsEveryField", taskListRoundTrip},
	{"TaskListAndSearchFilterOnTheHolderAndWaitingOnOwner", taskListBeside},
}

// pick is one of the values, or nil.
func pick[T any](r *rand.Rand, values ...T) *T {
	i := r.IntN(len(values) + 1)
	if i == len(values) {
		return nil
	}
	return &values[i]
}

func some[T any](r *rand.Rand, values ...T) []T {
	var out []T
	for _, v := range values {
		if r.IntN(3) == 0 {
			out = append(out, v)
		}
	}
	return out
}

// generatedTasks are tasks with values drawn from small sets, so filters match some and sort keys tie.
func generatedTasks(t *testing.T, r *rand.Rand, n int) ([]domain.Task, []time.Time) {
	t.Helper()
	times := []time.Time{at, at.Add(time.Minute), at.Add(time.Hour), at.Add(time.Hour + time.Microsecond)}
	statuses := []domain.Status{"inbox", "ready", "claimed", "in_progress", "needs_owner", "blocked", "in_review", "done", "dropped"}
	var tasks []domain.Task
	for i := range n {
		task := newTask(t, int64(i+1), domain.Input{fTitle: fmt.Sprintf("task %d", i+1)})
		task.Status = statuses[r.IntN(len(statuses))]
		task.Priority = []domain.Priority{"urgent", "high", "normal", "low"}[r.IntN(4)]
		task.Type = []domain.TaskType{domain.TypeTask, domain.TypeBug}[r.IntN(2)]
		task.Ordinal = []string{"aV", "aW", "aV0", "Z", "b10"}[r.IntN(5)]
		task.Lane, task.Project = pick(r, "a", "b"), pick(r, "x", "y")
		task.Repo, task.Area = pick(r, "r"), pick(r, "s", "t")
		task.ReasoningEffort, task.AgentKind = pick[domain.ReasoningEffort](r, "low", "max"), pick(r, "k")
		task.Risk, task.Resolution = pick[domain.Risk](r, "low", "high"), pick[domain.Resolution](r, "completed", "duplicate")
		task.Tags = some(r, "p", "q", "s")
		if task.Tags == nil {
			task.Tags = []string{}
		}
		if i > 1 {
			task.ParentID = pick(r, tasks[0].ID, tasks[1].ID)
		}
		task.CreatedBy = []uuid.UUID{user, uuid.Max}[r.IntN(2)]
		if r.IntN(4) == 0 {
			task.ExternalRef = new(fmt.Sprintf("ext-%d", i))
		}
		task.CreatedAt, task.UpdatedAt = times[r.IntN(4)], times[r.IntN(4)]
		task.StatusChangedAt = times[r.IntN(4)]
		task.ClosedAt, task.DueAt, task.DeletedAt = pick(r, times...), pick(r, times...), pick(r, times[0])
		tasks = append(tasks, task)
	}
	return tasks, times
}

// generatedQuery sets up to three filters, so most queries list some tasks, and a sort.
func generatedQuery(r *rand.Rand, tasks []domain.Task, times []time.Time) domain.TaskQuery {
	at := func() *time.Time { return &times[r.IntN(len(times))] }
	setters := []func(f *domain.TaskFilter){
		func(f *domain.TaskFilter) { f.Statuses = some[domain.Status](r, "inbox", "ready", "done", "blocked") },
		func(f *domain.TaskFilter) { f.IncludeClosed = true },
		func(f *domain.TaskFilter) { f.Types = []domain.TaskType{domain.TypeBug} },
		func(f *domain.TaskFilter) { f.Priorities = some[domain.Priority](r, "urgent", "low", "high") },
		func(f *domain.TaskFilter) { f.Lanes, f.Projects = some(r, "a"), some(r, "x", "y") },
		func(f *domain.TaskFilter) { f.Repos, f.Areas = some(r, "r"), some(r, "s") },
		func(f *domain.TaskFilter) {
			f.Efforts, f.AgentKinds = some[domain.ReasoningEffort](r, "max", "high"), some(r, "k")
		},
		func(f *domain.TaskFilter) {
			f.Risks, f.Resolutions = some[domain.Risk](r, "low"), some[domain.Resolution](r, "duplicate")
		},
		func(f *domain.TaskFilter) { f.Tags, f.AnyTags = some(r, "p", "q"), some(r, "q", "s") },
		func(f *domain.TaskFilter) { f.TopLevel = true },
		func(f *domain.TaskFilter) { f.Parent = &tasks[r.IntN(2)].ID },
		func(f *domain.TaskFilter) { f.CreatedBy, f.ExternalRef = pick(r, user), pick(r, "ext-3", "ext-4") },
		func(f *domain.TaskFilter) { f.CreatedAfter, f.CreatedBefore = at(), at() },
		func(f *domain.TaskFilter) { f.UpdatedAfter = at() },
		func(f *domain.TaskFilter) { f.ClosedAfter, f.DueBefore = pick(r, times...), pick(r, times...) },
		func(f *domain.TaskFilter) {
			f.Deleted = []domain.Deleted{domain.DeletedInclude, domain.DeletedOnly, domain.DeletedExclude}[r.IntN(3)]
		},
	}
	var f domain.TaskFilter
	for range r.IntN(4) {
		setters[r.IntN(len(setters))](&f)
	}
	keys := []domain.SortKey{"order", "created_at", "updated_at", "status_changed_at", "due_at", "number"}
	return domain.TaskQuery{Filter: f, Sort: domain.TaskSort{Key: keys[r.IntN(len(keys))], Desc: r.IntN(2) == 0}}
}

// taskListAgrees is 01#7.5's check: the store's list, read page by page, is the domain's rule over
// the same tasks, for generated filters and sorts.
func taskListAgrees(t *testing.T, s Subject) {
	r := rand.New(rand.NewPCG(23, 129)) //nolint:gosec // G404: a seeded source makes the run repeatable
	tasks, times := generatedTasks(t, r, 60)
	ctx := context.Background()
	for _, task := range tasks {
		if err := s.Tasks.InsertTask(ctx, task); err != nil {
			t.Fatalf("InsertTask: %v", err)
		}
	}
	listed := 0
	for i := range 300 {
		q := generatedQuery(r, tasks, times)
		want := domain.ListTasks(tasks, q, nil, len(tasks))
		if len(want) > 1 {
			listed++
		}
		limit := 1 + r.IntN(7)
		got := listAll(t, s, q, limit, len(tasks))
		if !slices.Equal(numbersOf(got), numbersOf(want)) {
			t.Fatalf("query %d %+v, pages of %d: the store listed %v; the domain %v", i, q, limit, numbersOf(got), numbersOf(want))
		}
	}
	if listed < 150 {
		t.Fatalf("only %d of 300 generated queries list two tasks or more: the check says little", listed)
	}
}

// listAll reads the list page by page, at most most tasks.
func listAll(t *testing.T, s Subject, q domain.TaskQuery, limit, most int) []domain.Task {
	t.Helper()
	var got []domain.Task
	var from *domain.Position
	for len(got) <= most {
		page, err := s.Tasks.ListTasks(context.Background(), ops.TaskListQuery{Query: q, After: from, Limit: limit})
		if err != nil {
			t.Fatalf("ListTasks %+v: %v", q, err)
		}
		got = append(got, page...)
		if len(page) < limit {
			break
		}
		from = new(q.Sort.PositionOf(page[len(page)-1]))
	}
	return got
}

func numbersOf(tasks []domain.Task) []int64 {
	out := []int64{}
	for _, t := range tasks {
		out = append(out, t.Number)
	}
	return out
}

// taskListBeside: holder reads the open attempt only, waiting_on_owner the status or an open
// question; alone, together and with a filter on the task, in a list's pages and in a search (04#7.2).
func taskListBeside(t *testing.T, s Subject) {
	ctx := context.Background()
	var tasks []domain.Task
	for i, status := range []domain.Status{
		domain.StatusInProgress, domain.StatusInProgress, domain.StatusNeedsOwner, domain.StatusReady, domain.StatusReady, domain.StatusInReview,
	} {
		task := newTask(t, int64(i+1), domain.Input{fTitle: "cobalt"})
		task.Status = status
		tasks = append(tasks, task)
	}
	tasks[0].Lane = new(laneOpus)
	other := worker("holder-two")
	if err := putActor(t, s, other); err != nil {
		t.Fatalf("PutActor: %v", err)
	}
	attempts := []domain.Attempt{newAttempt(tasks[0], 1, laneOpus), newAttempt(tasks[1], 1, laneOpus), newAttempt(tasks[2], 1, laneOpus), newAttempt(tasks[3], 1, laneOpus)}
	attempts[1].Holder = other.ID
	attempts[3].End(domain.OutcomeReleased, domain.OwnerActorID(), nil, at) // ended: held by nobody
	if err := insertAttempts(t, s, tasks, attempts...); err != nil {
		t.Fatalf("insert: %v", err)
	}
	open, closed := newQuestion(t, s, tasks[0], false), newQuestion(t, s, tasks[4], true)
	closed.State, closed.WithdrawnNote, closed.ClosedAt = domain.QuestionWithdrawn, new("not needed"), &at
	if err := insertQuestions(t, s, nil, open, closed); err != nil {
		t.Fatalf("insert questions: %v", err)
	}
	owner, two := domain.OwnerHandle, other.Handle
	for name, c := range map[string]struct {
		f    domain.TaskFilter
		want []int64
	}{
		"held by the owner":          {domain.TaskFilter{Holders: []string{owner}}, []int64{1, 3}},
		"held by either":             {domain.TaskFilter{Holders: []string{owner, two}}, []int64{1, 2, 3}},
		"held by nobody known":       {domain.TaskFilter{Holders: []string{"nobody"}}, []int64{}},
		"waiting":                    {domain.TaskFilter{WaitingOnOwner: new(true)}, []int64{1, 3, 6}},
		"not waiting":                {domain.TaskFilter{WaitingOnOwner: new(false)}, []int64{2, 4, 5}},
		"held and waiting":           {domain.TaskFilter{Holders: []string{owner, two}, WaitingOnOwner: new(true)}, []int64{1, 3}},
		"held, not waiting":          {domain.TaskFilter{Holders: []string{owner, two}, WaitingOnOwner: new(false)}, []int64{2}},
		"held and waiting in a lane": {domain.TaskFilter{Holders: []string{owner}, WaitingOnOwner: new(true), Lanes: []string{laneOpus}}, []int64{1}},
	} {
		if got := numbersOf(listAll(t, s, domain.TaskQuery{Filter: c.f, Sort: domain.TaskSort{Key: domain.SortNumber}}, 2, len(tasks))); !slices.Equal(got, c.want) {
			t.Errorf("%s: listed %v; want %v", name, got, c.want)
		}
		hits, err := s.Tasks.SearchTasks(ctx, ops.TaskSearchQuery{Phrase: "cobalt", Filter: c.f, Limit: 10})
		found := []int64{}
		for _, h := range hits {
			found = append(found, h.Task.Number)
		}
		if slices.Sort(found); err != nil || !slices.Equal(found, c.want) {
			t.Errorf("%s: found %v, %v; want %v", name, found, err, c.want)
		}
	}
}

// taskListRoundTrip: a listed task holds every field as Task reads it.
func taskListRoundTrip(t *testing.T, s Subject) {
	ctx := context.Background()
	parent := newTask(t, 1, domain.Input{})
	full := fullTask(t, 2, parent.ID)
	for _, task := range []domain.Task{parent, full} {
		if err := s.Tasks.InsertTask(ctx, task); err != nil {
			t.Fatalf("InsertTask: %v", err)
		}
	}
	q := domain.TaskQuery{Filter: domain.TaskFilter{Deleted: domain.DeletedInclude, IncludeClosed: true}, Sort: domain.TaskSort{Key: domain.SortNumber}}
	got, err := s.Tasks.ListTasks(ctx, ops.TaskListQuery{Query: q, Limit: 10})
	want, werr := s.Tasks.Task(ctx, full.ID)
	if err != nil || werr != nil || len(got) != 2 || !reflect.DeepEqual(got[1], want) {
		t.Fatalf("ListTasks = %+v, %v; want the parent and %+v (%v)", got, err, want, werr)
	}
}
