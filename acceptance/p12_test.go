package acceptance_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// P-12: link a task to things outside Ergon (docs/requirements/producer.md). Each criterion runs
// through REST and through MCP. A task "lists" what task.get returns with include=attachments
// (decision P2-e).

// referenceOf is one reference of each kind, with a label.
var referenceOf = []map[string]any{
	{"kind": "link", "url": "https://example.test/spec", "title": "The spec"},
	{"kind": "path", "path": "docs/05-mcp.md", "locator": "section 14", "title": "The parity table"},
	{"kind": "commit", "repo": "zbmowrey/ergon", "ref": "0123abc", "title": "The fix"},
	{"kind": "pull_request", "repo": "zbmowrey/ergon", "external_id": "42", "title": "The review"},
	{"kind": "pull_request", "url": "https://example.test/pull/43"},
	{"kind": "knowledge", "external_system": "know", "external_id": "ergon-map", "title": "The map"},
}

// addReference adds one reference to a task over one surface: the status or tool code ("" when
// accepted), and the answer.
func addReference(t *testing.T, surface, task string, ref map[string]any) (string, map[string]any) {
	t.Helper()
	body := maps.Clone(ref)
	if surface == "rest" {
		status, out := api(t, http.MethodPost, "/tasks/"+task+"/attachments", body, "")
		if status == http.StatusCreated {
			return "", out
		}
		return str(out["code"]), out
	}
	body["task"] = task
	out, code := tool(t, mcpSession(t), "attachment_add", body)
	if code != "" {
		return code, out
	}
	got, _ := out["attachment"].(map[string]any)
	return "", got
}

// attachmentsOf is what the task lists over one surface: each attachment by kind and label.
func attachmentsOf(t *testing.T, surface, task string) []map[string]any {
	t.Helper()
	var got map[string]any
	if surface == "rest" {
		_, got = api(t, http.MethodGet, "/tasks/"+task+"?include=attachments", nil, "")
	} else {
		var code string
		if got, code = tool(t, mcpSession(t), "task_get", map[string]any{"task": task, "include": []string{"attachments"}}); code != "" {
			t.Fatalf("task_get: %s %v", code, got)
		}
	}
	var out []map[string]any
	items, _ := got["attachments"].([]any)
	for _, item := range items {
		a, _ := item.(map[string]any)
		out = append(out, a)
	}
	return out
}

func TestP12_AC1_TheTaskListsEachReferenceWithItsKindAndLabel(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		task, _, _, _ := fileWords(t, s, unique("P12 AC1"), "words")
		for _, ref := range referenceOf {
			if code, got := addReference(t, s, task, ref); code != "" || got["kind"] != ref["kind"] || got["title"] != ref["title"] || got["role"] != "context" {
				t.Fatalf("%s: adding %v: %s %v", s, ref, code, got)
			}
		}
		for _, over := range []string{"rest", "mcp"} {
			holdsReferences(t, s+" over "+over, attachmentsOf(t, over, task))
		}
	}
}

// holdsReferences checks that got lists referenceOf, each with its kind and label, in order.
func holdsReferences(t *testing.T, what string, got []map[string]any) {
	t.Helper()
	if len(got) != len(referenceOf) {
		t.Fatalf("%s: the task lists %d attachments, want %d: %v", what, len(got), len(referenceOf), got)
	}
	for i, ref := range referenceOf {
		if got[i]["kind"] != ref["kind"] || got[i]["title"] != ref["title"] {
			t.Errorf("%s: attachment %d is %v %v, want %v %v", what, i, got[i]["kind"], got[i]["title"], ref["kind"], ref["title"])
		}
	}
}

func TestP12_AC2_AFormThatDoesNotFitItsKindIsRefusedWithTheExpectedForm(t *testing.T) {
	for _, c := range []struct {
		ref        map[string]any
		field, say string
	}{
		{map[string]any{"kind": "link", "url": "example.test/spec"}, "url", "scheme"},
		{map[string]any{"kind": "link", "url": "ftp://example.test/spec"}, "url", "scheme"},
		{map[string]any{"kind": "link"}, "url", "required"},
		{map[string]any{"kind": "commit", "repo": "zbmowrey/ergon", "ref": "main"}, "ref", "hexadecimal"},
		{map[string]any{"kind": "commit", "ref": "0123abc"}, "repo", "required"},
		{map[string]any{"kind": "pull_request", "repo": "zbmowrey/ergon", "external_id": "forty-two"}, "external_id", "digits"},
		{map[string]any{"kind": "pull_request", "repo": "zbmowrey/ergon"}, "external_id", "required"},
		{map[string]any{"kind": "knowledge", "external_system": "know"}, "external_id", "required"},
		{map[string]any{"kind": "path"}, "path", "required"},
		{map[string]any{"kind": "file"}, "kind", "attachment.upload"},
		{map[string]any{"kind": "diary"}, "kind", "one of"},
	} {
		for _, s := range []string{"rest", "mcp"} {
			task, _, _, _ := fileWords(t, s, unique("P12 AC2"), "words")
			before := highWater(t)
			code, out := addReference(t, s, task, c.ref)
			if code != "validation_failed" || !contains(t, out, `"field":"`+c.field+`"`) || !strings.Contains(strings.ToLower(toJSON(t, out)), c.say) {
				t.Errorf("%s, %v: %q %v; want validation_failed naming %s and %q", s, c.ref, code, out, c.field, c.say)
			}
			if after, got := highWater(t), attachmentsOf(t, s, task); after != before || len(got) != 0 {
				t.Errorf("%s, %v: %d events and %d attachments written by a refusal; want none", s, c.ref, after-before, len(got))
			}
		}
	}
}

func TestP12_AC3_TheReferenceIsStoredAndNeverFetched(t *testing.T) {
	var hits atomic.Int64
	site := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer site.Close()
	for _, s := range []string{"rest", "mcp"} {
		task, _, _, _ := fileWords(t, s, unique("P12 AC3"), "words")
		for _, url := range []string{site.URL + "/spec", "https://never-resolves.invalid/a/b"} {
			if code, got := addReference(t, s, task, map[string]any{"kind": "link", "url": url}); code != "" || got["url"] != url {
				t.Errorf("%s: adding %s: %s %v; want it stored as sent", s, url, code, got)
			}
		}
		if got := attachmentsOf(t, s, task); len(got) != 2 || got[0]["url"] != site.URL+"/spec" {
			t.Errorf("%s: the task lists %v", s, got)
		}
	}
	time.Sleep(500 * time.Millisecond) // a fetch would be in flight by now
	if n := hits.Load(); n != 0 {
		t.Errorf("the reference's address was fetched %d times; want never", n)
	}
}
