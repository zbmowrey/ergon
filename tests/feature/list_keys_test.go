package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// flowTasks files n tasks into a project and closes the first closed of them; it returns their keys
// in creation order.
func flowTasks(t *testing.T, client *laraveltest.Client, project string, n, closed int) []string {
	t.Helper()
	ctx := client.Context()
	core := services.From(ctx).Core
	keys := make([]string, 0, n)
	for i := range n {
		in := domain.Input{"title": fmt.Sprintf("%s task %d", project, i), "goal": "g", "project": project, "lane": domain.LaneAny}
		task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: in})
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		if i < closed {
			reason := "did it"
			if _, err = core.CloseTask(ctx, ownerCaller, ops.TaskClose{Task: task.Key, Reason: &reason}); err != nil {
				t.Fatalf("CloseTask: %v", err)
			}
		}
		keys = append(keys, task.Key)
	}
	return keys
}

// W6-08: keys= opens the tasks named, open or closed, in the order given, skipping a key that names
// no task, a repeated key once, and refusing a list longer than a page.
func TestListKeysShowsExactlyTheTasksNamed(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	keys := flowTasks(t, client, "w608-keys", 3, 1)

	named := []string{keys[2], keys[0], "ZZZ-999999", keys[2]}
	page := listPage(t, client, url.Values{"keys": {strings.Join(named, ",")}, "status": {"ready"}})
	got := titles(t, page)
	if len(got) != 2 || !strings.HasSuffix(got[0], "task 2") || !strings.HasSuffix(got[1], "task 0") {
		t.Errorf("the List shows %v; want task 2 then task 0 (closed too), the repeat and the unknown key left out", got)
	}

	// A key that task.get would resolve to the closest task by its number is not what was named.
	number := keys[0][strings.LastIndex(keys[0], "-")+1:]
	if got := titles(t, listPage(t, client, url.Values{"keys": {"ZZZ-" + number}})); len(got) != 0 {
		t.Errorf("a key with another prefix shows %v; want none", got)
	}

	many := make([]string, 0, ops.PageMax+1)
	for i := range ops.PageMax + 1 {
		many = append(many, fmt.Sprintf("W608-%d", i))
	}
	page = listPage(t, client, url.Values{"keys": {strings.Join(many, ",")}})
	if problem, _ := page["problem"].(string); !strings.Contains(problem, "at most") {
		t.Errorf("a list longer than a page gives %q, want a sentence saying so", problem)
	}
}
