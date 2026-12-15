package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// titleEdit is the task page's history entry of the edit that set the title to title.
func titleEdit(t *testing.T, body, title string) map[string]any {
	t.Helper()
	timeline, _ := pageObject(t, body).Props["timeline"].(map[string]any)
	entries, _ := timeline["entries"].([]any)
	for _, e := range entries {
		m, _ := e.(map[string]any)
		changes, _ := m["changes"].([]any)
		for _, c := range changes {
			if ch, _ := c.(map[string]any); ch["field"] == "title" && ch["after"] == title && m["action"] != "task.create" {
				return m
			}
		}
	}
	t.Fatalf("no edit to %q in the timeline: %v", title, entries)
	return nil
}

// W5-17: the field editor prompts for a reason; given, it is stored with the break-glass edit and
// shown in the history; left blank, the edit still saves with the reason empty.
func TestO15_AC1_O15_AC5_AFieldEditKeepsItsPromptedReason(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "reason me"}})
	if err != nil {
		t.Fatal(err)
	}
	post := client.WithoutRedirects()
	v := strconv.FormatInt(task.Version, 10)
	post.Post("/t/"+task.Key+"/fields", url.Values{
		"field": {"title"}, "value": {"reasoned"}, "version": {v}, "reason": {"the title was wrong"},
	}).AssertRedirect("/t/" + task.Key)
	e := titleEdit(t, client.Get("/t/"+task.Key).AssertOK().Body, "reasoned")
	if e["reason"] != "the title was wrong" || e["break_glass"] != true {
		t.Fatalf("the edit's history entry: want the reason and break-glass, got %v", e)
	}

	next := strconv.FormatInt(task.Version+1, 10)
	post.Post("/t/"+task.Key+"/fields", url.Values{
		"field": {"title"}, "value": {"no reason"}, "version": {next}, "reason": {"  "},
	}).AssertRedirect("/t/" + task.Key)
	got, _ := core.GetTask(ctx, ownerCaller, task.Key)
	if got.Title != "no reason" {
		t.Fatalf("an edit without a reason must still save, title %q", got.Title)
	}
	if r, ok := titleEdit(t, client.Get("/t/"+task.Key).AssertOK().Body, "no reason")["reason"]; ok && r != nil && r != "" {
		t.Errorf("a blank reason is recorded empty, got %v", r)
	}
}
