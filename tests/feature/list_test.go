package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The List at /tasks (07#3.1, W5-01): task.list's filters, sort and page by the same names as
// REST, task.search's hits for q, and a problem in words for an address it cannot read. Each test
// files into a project of its own, since other tests leave tasks behind (B5).

func fileIn(t *testing.T, client *laraveltest.Client, project, title, priority string) {
	t.Helper()
	s := services.From(client.Context())
	in := domain.Input{"title": title, "project": project, "priority": priority}
	if _, err := s.Core.CreateTask(client.Context(), ownerCaller, ops.TaskInput{Fields: in}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
}

// listPage is the page prop of /tasks?query.
func listPage(t *testing.T, client *laraveltest.Client, query url.Values) map[string]any {
	t.Helper()
	body := client.Get("/tasks?" + query.Encode()).AssertOK().AssertInertia("Tasks").Body
	page, ok := pageObject(t, body).Props["page"].(map[string]any)
	if !ok {
		t.Fatalf("no page prop: %v", pageObject(t, body).Props)
	}
	return page
}

func titles(t *testing.T, page map[string]any) []string {
	t.Helper()
	items, _ := page["items"].([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		row, _ := it.(map[string]any)
		title, _ := row["title"].(string)
		out = append(out, title)
	}
	return out
}

func ownerOnList(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := tests.New(t)
	user := client.Create(factories.User)
	return client.ActingAs(&user)
}

func TestO02_AC1_O02_AC3_TheListFiltersAndSortsByTheAddress(t *testing.T) {
	client := ownerOnList(t)
	fileIn(t, client, "w501-filter", "Low one", "low")
	fileIn(t, client, "w501-filter", "Urgent one", "urgent")

	if got := titles(t, listPage(t, client, url.Values{"project": {"w501-filter"}})); len(got) != 2 || got[0] != "Urgent one" {
		t.Errorf("pull order: want the urgent task first of 2, got %v", got)
	}
	if got := titles(t, listPage(t, client, url.Values{"project": {"w501-filter"}, "priority": {"low"}})); len(got) != 1 || got[0] != "Low one" {
		t.Errorf("priority=low: want only the low task, got %v", got)
	}
	if got := titles(t, listPage(t, client, url.Values{"project": {"w501-filter"}, "status": {"done"}})); len(got) != 0 {
		t.Errorf("status=done: want none, got %v", got)
	}
}

func TestO01_AC2_TheListLoadsMoreAfterItsCursorNoneTwice(t *testing.T) {
	client := ownerOnList(t)
	for _, title := range []string{"First", "Second", "Third"} {
		fileIn(t, client, "w501-more", title, "normal")
	}
	q := url.Values{"project": {"w501-more"}, "sort": {"number"}, "limit": {"2"}}
	first := listPage(t, client, q)
	cursor, _ := first["next_cursor"].(string)
	if got := titles(t, first); len(got) != 2 || cursor == "" {
		t.Fatalf("first page: want 2 rows and a cursor, got %v and %q", got, cursor)
	}
	q.Set("cursor", cursor)
	rest := listPage(t, client, q)
	if got := titles(t, rest); len(got) != 1 || got[0] != "Third" || rest["next_cursor"] != "" {
		t.Errorf("next page: want only Third and no cursor, got %v and %v", got, rest["next_cursor"])
	}
}

// O-01 criterion 3 at the page layer: with 1,000 open tasks the List's first screen of rows is read
// and sent within 1 second (E5.3 measures the browser on the cluster).
func TestO01_AC3_TheFirstScreenOfAThousandTasksWithinOneSecond(t *testing.T) {
	client := ownerOnList(t)
	for i := range 1000 {
		fileIn(t, client, "w511-thousand", "Made-up task "+strconv.Itoa(i), "normal")
	}
	start := time.Now()
	got := titles(t, listPage(t, client, url.Values{"project": {"w511-thousand"}}))
	if took := time.Since(start); len(got) == 0 || took > time.Second {
		t.Errorf("first screen: %d rows in %s, want rows within 1 s", len(got), took)
	}
}

func TestO02_AC2_TheListSearchesForQ(t *testing.T) {
	client := ownerOnList(t)
	fileIn(t, client, "w501-search", "Rotate the kiwi credentials", "normal")
	fileIn(t, client, "w501-search", "Something else", "normal")

	got := titles(t, listPage(t, client, url.Values{"project": {"w501-search"}, "q": {"kiwi"}, "sort": {"-updated_at"}}))
	if len(got) != 1 || got[0] != "Rotate the kiwi credentials" {
		t.Errorf("q=kiwi: want the one task with the word, got %v", got)
	}
}

func TestAnAddressItCannotReadShowsAProblemNotAnError(t *testing.T) {
	client := ownerOnList(t)

	page := listPage(t, client, url.Values{"sort": {"sideways"}})
	if p, _ := page["problem"].(string); p == "" || len(titles(t, page)) != 0 {
		t.Errorf("sort=sideways: want a problem and no rows, got %v", page)
	}
	page = listPage(t, client, url.Values{"q": {"x"}})
	if p, _ := page["problem"].(string); p == "" {
		t.Errorf("q=x (too short): want a problem, got %v", page)
	}
	page = listPage(t, client, url.Values{"q": {"kiwi"}, "flag": {"aging"}})
	if p, _ := page["problem"].(string); !strings.Contains(p, "flag") {
		t.Errorf("q with flag: want a problem naming flag, got %v", page)
	}
}

func TestTheListOffersTheLanesAndTags(t *testing.T) {
	client := ownerOnList(t)
	props := pageObject(t, client.Get("/tasks").AssertOK().Body).Props
	if _, ok := props["lanes"].([]any); !ok {
		t.Errorf("lanes: want a list, got %v", props["lanes"])
	}
	if _, ok := props["tags"].([]any); !ok {
		t.Errorf("tags: want a list, got %v", props["tags"])
	}
}
