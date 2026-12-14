package acceptance_test

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

// P-06: classify a task (docs/requirements/producer.md): type, tags, project, repo or app and area.
// Each criterion runs through REST and through MCP, as a Producer agent of its own (as P-14: the
// owner's writes are near their rate already); the list is read over REST.

var (
	classifierOnce   sync.Once
	classifierSecret string
)

func classifier(t *testing.T) string {
	t.Helper()
	classifierOnce.Do(func() {
		_, classifierSecret = agent(t, slug("p06-producer"), []string{"read", "produce"}, []string{"read", "produce"})
	})
	return classifierSecret
}

// fileToClassify files a task in project p06 as the P-06 agent and returns its id.
func fileToClassify(t *testing.T, title string) string {
	t.Helper()
	code, body := apiAs(t, classifier(t), http.MethodPost, "/tasks", map[string]any{"title": title, "project": "p06"})
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"])
}

// changeOver sends task.update over one surface as the P-06 agent: the refusal code ("" when
// accepted) and the answer.
func changeOver(t *testing.T, surface, id string, args map[string]any) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, classifier(t), http.MethodPatch, "/tasks/"+id, args)
		if status == http.StatusOK {
			return "", body
		}
		return str(body["code"]), body
	}
	in := map[string]any{"task": id}
	maps.Copy(in, args)
	out, code := tool(t, mcpSessionAs(t, classifier(t)), "task_update", in)
	return code, out
}

// classified reads the task as the P-06 agent.
func classified(t *testing.T, id string) map[string]any {
	t.Helper()
	code, body := apiAs(t, classifier(t), http.MethodGet, "/tasks/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("task.get: %d %v", code, body)
	}
	return body
}

// tagOver sends task.tag or task.untag (op "tag" or "untag") over one surface: the refusal code
// ("" when accepted) and the answer.
func tagOver(t *testing.T, surface, op, id string, names ...string) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, classifier(t), http.MethodPost, "/tasks/"+id+"/"+op, map[string]any{"names": names, "reason": "P-06"})
		if status == http.StatusOK {
			return "", body
		}
		return str(body["code"]), body
	}
	out, code := tool(t, mcpSessionAs(t, classifier(t)), "task_"+op, map[string]any{"task": id, "tags": names, "reason": "P-06"})
	return code, out
}

// filtered reads task.list over REST with the query and says whether the task with id is on the page.
func filtered(t *testing.T, query url.Values, id string) bool {
	t.Helper()
	query.Set("limit", "200")
	code, body := apiAs(t, classifier(t), http.MethodGet, "/tasks?"+query.Encode(), nil)
	if code != http.StatusOK {
		t.Fatalf("task.list %s: %d %v", query.Encode(), code, body)
	}
	items, _ := body["items"].([]any)
	return slices.ContainsFunc(items, func(i any) bool { m, _ := i.(map[string]any); return m["id"] == id })
}

func TestP06_AC1_TypeTagsProjectRepoAndAreaAreStoredAndFilterable(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		project := strings.ReplaceAll(unique("p06-"+s), " ", "-")
		id := fileToClassify(t, unique("P06 AC1"))
		classify(t, s, id, map[string]any{"type": "research", "project": project, "repo": "zbmowrey/ergon", "area": "intake", "expected_version": 1})
		for _, q := range []url.Values{
			{"project": {project}},
			{"project": {project}, "type": {"research"}},
			{"project": {project}, "repo": {"zbmowrey/ergon"}},
			{"project": {project}, "area": {"intake"}},
			{"project": {project}, "tag": {"p06-filed"}},
		} {
			if !filtered(t, q, id) {
				t.Errorf("%s: task.list %s does not hold the task", s, q.Encode())
			}
		}
		if filtered(t, url.Values{"project": {project}, "type": {"bug"}}, id) || filtered(t, url.Values{"project": {project}, "area": {"other"}}, id) {
			t.Errorf("%s: a filter on another type or area holds the task", s)
		}
	}
}

// classify sets the fields over one surface with task.update, tags the task p06-filed with
// task.tag, and reads each back.
func classify(t *testing.T, surface, id string, set map[string]any) {
	t.Helper()
	if code, out := changeOver(t, surface, id, set); code != "" {
		t.Fatalf("%s: task.update refused %s %v", surface, code, out)
	}
	if code, out := tagOver(t, surface, "tag", id, "p06-filed"); code != "" {
		t.Fatalf("%s: task.tag refused %s %v", surface, code, out)
	}
	got := classified(t, id)
	for _, f := range []string{"type", "project", "repo", "area"} {
		if got[f] != set[f] {
			t.Errorf("%s: %s is %v, want %v", surface, f, got[f], set[f])
		}
	}
	if toJSON(t, got["tags"]) != `["p06-filed"]` {
		t.Errorf("%s: tags %v", surface, got["tags"])
	}
}

func TestP06_AC2_TagsThatDifferOnlyInCaseOrSpacesAreOneTag(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id := fileToClassify(t, unique("P06 AC2"))
		code, out := tagOver(t, s, "tag", id, " P06-Case", "p06-case", "P06-CASE ")
		if code != "" {
			t.Fatalf("%s: refused %s %v", s, code, out)
		}
		before := highWater(t)
		if code, _ := tagOver(t, s, "tag", id, "p06-CASE"); code != "" || len(eventsOf(t, before, id)) != 0 {
			t.Errorf("%s: tagging with a tag the task holds was refused (%s) or wrote an event", s, code)
		}
		if got := classified(t, id); toJSON(t, got["tags"]) != `["p06-case"]` || num(got["version"]) != 2 {
			t.Errorf("%s: tags %v at version %v; want one tag p06-case at version 2", s, got["tags"], got["version"])
		}
		if !filtered(t, url.Values{"tag": {" P06-Case"}, "project": {"p06"}}, id) {
			t.Errorf("%s: the tag filter in another case does not find the task", s)
		}
	}
}

func TestP06_AC3_AnUnknownTypeIsRefusedListingTheAllowedTypes(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id := fileToClassify(t, unique("P06 AC3"))
		code, out := changeOver(t, s, id, map[string]any{"type": "epic", "expected_version": 1})
		if code != "validation_failed" || !strings.Contains(toJSON(t, out), "one of task, bug, research, chore, decision, group") {
			t.Errorf("%s: %s %v; want validation_failed listing the allowed types", s, code, out)
		}
		if got := classified(t, id); got["type"] != "task" || num(got["version"]) != 1 {
			t.Errorf("%s: the refused type changed the task: %v", s, got)
		}
	}
}

func TestP06_AC4_ATagAddedAndOneRemovedInOneChangeBothHappenAndTheHistoryRecordsEach(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id := fileToClassify(t, unique("P06 AC4"))
		if code, out := tagOver(t, s, "tag", id, "p06-keep", "p06-old"); code != "" {
			t.Fatalf("%s: task.tag refused %s %v", s, code, out)
		}
		before := highWater(t)
		if code, out := changeOver(t, s, id, map[string]any{"tags": []string{"p06-keep", "P06-New"}, "expected_version": 2, "reason": "retag"}); code != "" {
			t.Fatalf("%s: task.update refused %s %v", s, code, out)
		}
		if got := classified(t, id); toJSON(t, got["tags"]) != `["p06-keep","p06-new"]` {
			t.Errorf("%s: tags %v; want p06-keep and p06-new", s, got["tags"])
		}
		events := eventsOf(t, before, id)
		if len(events) != 1 || !tagsChanged(t, events[0], `["p06-keep","p06-old"]`, `["p06-keep","p06-new"]`) {
			t.Errorf("%s: the history does not record p06-old removed and p06-new added: %v", s, events)
		}
		if code, out := tagOver(t, s, "untag", id, " P06-NEW"); code != "" || toJSON(t, classified(t, id)["tags"]) != `["p06-keep"]` {
			t.Errorf("%s: task.untag of p06-new in another case: %s %v", s, code, out)
		}
	}
}

// tagsChanged says whether the event records the task's tags going from before to after (JSON).
func tagsChanged(t *testing.T, e map[string]any, before, after string) bool {
	t.Helper()
	changes, _ := e["changes"].([]any)
	return slices.ContainsFunc(changes, func(c any) bool {
		m, _ := c.(map[string]any)
		return m["field"] == "tags" && toJSON(t, m["before"]) == before && toJSON(t, m["after"]) == after
	})
}
