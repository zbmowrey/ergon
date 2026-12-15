package acceptance_test

import (
	"net/http"
	"net/url"
	"testing"
)

// The reads and admin writes no story's test drives over one of its surfaces (W2-48 review,
// E2.1 clause 2): MCP task_list, task_history, actor_me and tag_list, and REST GET /tags,
// PATCH /tags/{tag} and PUT /settings/{key}.

// taggedTask files a task carrying a tag no other task holds and returns its id, key and tag.
func taggedTask(t *testing.T) (string, string, string) {
	t.Helper()
	tag := slug("rd")
	code, body := api(t, http.MethodPost, "/tasks", map[string]any{"title": unique("reads"), "tags": []string{tag}}, "")
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"]), str(body["key"]), tag
}

// tagIn follows a tag list's pages until it finds name; nil when no page holds it.
func tagIn(t *testing.T, page func(cursor string) map[string]any, name string) map[string]any {
	t.Helper()
	cursor := ""
	for range 200 {
		p := page(cursor)
		items, _ := p["items"].([]any)
		for _, it := range items {
			if m, _ := it.(map[string]any); m["name"] == name {
				return m
			}
		}
		if cursor = str(p["next_cursor"]); cursor == "" {
			return nil
		}
	}
	return nil
}

func restTags(t *testing.T) func(string) map[string]any {
	return func(cursor string) map[string]any {
		path := "/tags?limit=100"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		code, p := api(t, http.MethodGet, path, nil, "")
		if code != http.StatusOK {
			t.Fatalf("GET /tags: %d %v", code, p)
		}
		return p
	}
}

func TestTaskList_MCPListsAKnownTask(t *testing.T) {
	id, _, tag := taggedTask(t)
	out, code := tool(t, mcpSession(t), "task_list", map[string]any{"tags": []string{tag}})
	items, _ := out["items"].([]any)
	if code != "" || len(items) != 1 {
		t.Fatalf("task_list by tag: %s %v", code, out)
	}
	if row, _ := items[0].(map[string]any); row["id"] != id {
		t.Errorf("task_list's row: %v, want %s", row, id)
	}
}

func TestTaskHistory_MCPReadsATasksEvents(t *testing.T) {
	id, key, _ := taggedTask(t)
	out, code := tool(t, mcpSession(t), "task_history", map[string]any{"task": key})
	items, _ := out["items"].([]any)
	if code != "" || len(items) == 0 {
		t.Fatalf("task_history: %s %v", code, out)
	}
	for _, it := range items {
		if e, _ := it.(map[string]any); e["task_id"] != id {
			t.Errorf("task_history holds another task's event: %v", e)
		}
	}
}

func TestActorMe_MCPNamesTheCaller(t *testing.T) {
	code, rest := api(t, http.MethodGet, "/actors/me", nil, "")
	if code != http.StatusOK {
		t.Fatalf("GET /actors/me: %d %v", code, rest)
	}
	out, tc := tool(t, mcpSession(t), "actor_me", map[string]any{})
	restActor, _ := rest["actor"].(map[string]any)
	mcpActor, _ := out["actor"].(map[string]any)
	if tc != "" || mcpActor["handle"] == nil || mcpActor["handle"] != restActor["handle"] {
		t.Errorf("actor_me: %s %v; REST %v", tc, out, rest)
	}
}

func TestTagList_BothSurfacesCountAUsedTag(t *testing.T) {
	_, _, tag := taggedTask(t)
	cs := mcpSession(t)
	mcpTags := func(cursor string) map[string]any {
		args := map[string]any{"limit": 100}
		if cursor != "" {
			args["cursor"] = cursor
		}
		out, code := tool(t, cs, "tag_list", args)
		if code != "" {
			t.Fatalf("tag_list: %s %v", code, out)
		}
		return out
	}
	for name, page := range map[string]func(string) map[string]any{"rest": restTags(t), "mcp": mcpTags} {
		if got := tagIn(t, page, tag); got == nil || num(got["uses"]) != 1 {
			t.Errorf("%s: tag %s: %v, want uses 1", name, tag, got)
		}
	}
}

func TestTagUpdate_RESTSetsTheTagAndWritesOneEvent(t *testing.T) {
	_, _, tag := taggedTask(t)
	before := highWater(t)
	code, out := api(t, http.MethodPatch, "/tags/"+tag, map[string]any{"description": "acceptance", "reason": "E2.1"}, "")
	if code != http.StatusOK || out["description"] != "acceptance" {
		t.Fatalf("PATCH /tags: %d %v", code, out)
	}
	if n := highWater(t) - before; n != 1 {
		t.Errorf("PATCH /tags wrote %d events, want 1", n)
	}
	if got := tagIn(t, restTags(t), tag); got == nil || got["description"] != "acceptance" {
		t.Errorf("the updated tag: %v", got)
	}
}

func TestSettingSet_RESTSetsTheSettingAndWritesOneEvent(t *testing.T) {
	const key = "flow.over_expected_factor"
	for _, v := range []float64{1.75, 1.5} { // set, then back to the default
		before := highWater(t)
		code, out := api(t, http.MethodPut, "/settings/"+key, map[string]any{"value": v, "reason": "E2.1"}, "")
		if code != http.StatusOK || num(out["value"]) != v {
			t.Fatalf("PUT /settings/%s %v: %d %v", key, v, code, out)
		}
		if n := highWater(t) - before; n != 1 {
			t.Errorf("PUT /settings wrote %d events, want 1", n)
		}
	}
}
