package acceptance_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// P-01: file a task from the owner's words in one call (docs/requirements/producer.md). Each
// criterion runs through REST and through MCP.

var taskKey = regexp.MustCompile(`^[A-Z][A-Z0-9]*-[1-9][0-9]*$`)

// fileWords files a task with a title and the owner's words over one surface and returns the id,
// the key, the status and the url its answer gives.
func fileWords(t *testing.T, surface, title, words string) (id, key, status, url string) {
	t.Helper()
	if surface == "rest" {
		code, body := api(t, http.MethodPost, "/tasks", map[string]any{"title": title, "owner_words": words}, "")
		if code != http.StatusCreated {
			t.Fatalf("task.create: %d %v", code, body)
		}
		return str(body["id"]), str(body["key"]), str(body["status"]), str(body["url"])
	}
	out, code := tool(t, mcpSession(t), "task_create", map[string]any{"title": title, "owner_words": words})
	if code != "" {
		t.Fatalf("task_create: %s %v", code, out)
	}
	ref, _ := out["task"].(map[string]any)
	return str(ref["id"]), str(ref["key"]), str(ref["status"]), str(out["url"])
}

func TestP01_AC1_OneCallFilesInInboxWithIDKeyAndLink(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id, key, status, url := fileWords(t, s, unique("P01 AC1"), "Please look at the flaky test.")
		if id == "" || !taskKey.MatchString(key) || status != "inbox" || url != baseURL+"/t/"+key {
			t.Errorf("%s: id %q, key %q, status %q, url %q; want an id, a key, inbox and %s/t/<key>", s, id, key, status, url, baseURL)
		}
	}
}

func TestP01_AC2_TheOwnersWordsReadBackByteForByte(t *testing.T) {
	words := "Line one\nline two\r\n\n\"quoted\" and 'single'\n\n```go\nfmt.Println(\"hi\")\n```\nemoji 🙂👍🏽 ünïcödé\ttab   \n  trailing spaces   "
	for _, s := range []string{"rest", "mcp"} {
		id, _, _, _ := fileWords(t, s, unique("P01 AC2"), words)
		if code, got := api(t, http.MethodGet, "/tasks/"+id, nil, ""); code != http.StatusOK || got["owner_words"] != words {
			t.Errorf("%s, read over REST: %d %q, want the words sent", s, code, got["owner_words"])
		}
		if got, code := tool(t, mcpSession(t), "task_get", map[string]any{"task": id}); code != "" || got["owner_words"] != words {
			t.Errorf("%s, read over MCP: %s %q, want the words sent", s, code, got["owner_words"])
		}
	}
}

func TestP01_AC3_AgentsCannotChangeTheOwnersWordsTheOwnerCan(t *testing.T) {
	_, secret := agent(t, slug("p01-agent"), []string{"read", "produce"}, []string{"read", "produce"})
	status, filed := apiAs(t, secret, http.MethodPost, "/tasks", map[string]any{"title": unique("P01 AC3"), "owner_words": "first words"})
	id := str(filed["id"])
	if status != http.StatusCreated {
		t.Fatalf("task.create as the agent: %d %v", status, filed)
	}
	status, problem := apiAs(t, secret, http.MethodPatch, "/tasks/"+id, map[string]any{"owner_words": "an agent's rewording", "expected_version": 1})
	if errs, _ := problem["errors"].([]any); status != http.StatusUnprocessableEntity || problem["code"] != "field_not_writable" ||
		len(errs) != 1 || !strings.Contains(toJSON(t, errs[0]), `"field":"owner_words"`) || !strings.Contains(str(problem["detail"]), "write-once for agents") {
		t.Errorf("REST, an agent changing the owner's words: %d %v", status, problem)
	}
	if out, code := tool(t, mcpSessionAs(t, secret), "task_update", map[string]any{"task": id, "owner_words": nil, "expected_version": 1}); code != "field_not_writable" {
		t.Errorf("MCP, an agent clearing the owner's words: %s %v", code, out)
	}
	before := highWater(t)
	if status, body := api(t, http.MethodPatch, "/tasks/"+id, map[string]any{"owner_words": "the owner's own words", "expected_version": 1}, ""); status != http.StatusOK {
		t.Fatalf("the owner changing the words: %d %v", status, body)
	}
	events := eventsOf(t, before, id)
	if len(events) != 1 || events[0]["action"] != "task.update" || !hasChange(events[0], "owner_words", "first words", "the owner's own words") {
		t.Errorf("the history does not keep the old words: %v", events)
	}
}

func TestP01_AC4_ATitleMissingOrTooLongCreatesNothingAndNamesTheRule(t *testing.T) {
	cs := mcpSession(t)
	for _, c := range []struct {
		in   map[string]any
		rule string
	}{
		{map[string]any{"owner_words": "no title"}, "required"},
		{map[string]any{"title": strings.Repeat("x", 201), "owner_words": "too long"}, "too_long"},
	} {
		before := highWater(t)
		status, problem := api(t, http.MethodPost, "/tasks", c.in, "")
		if status != http.StatusUnprocessableEntity || !strings.Contains(toJSON(t, problem["errors"]), `"code":"`+c.rule+`","field":"title"`) {
			t.Errorf("REST %s: %d %v", c.rule, status, problem)
		}
		out, code := tool(t, cs, "task_create", c.in)
		if code != "validation_failed" || !strings.Contains(toJSON(t, out), `"code":"`+c.rule+`","field":"title"`) {
			t.Errorf("MCP %s: %s %v", c.rule, code, out)
		}
		if after := highWater(t); after != before {
			t.Errorf("%s: %d events written; want none", c.rule, after-before)
		}
	}
}

// set are the fields a task filed with a title and the owner's words holds values in: what Ergon
// sets (identity, status, times, counters) and the defaults the field table names (02#4: type
// task, priority normal, no tags, no approval or review asked, an empty custom object).
var set = map[string]bool{
	"id": true, "number": true, "key": true, "title": true, "owner_words": true, "created_by": true, "status": true,
	"ordinal": true, "version": true, "attempt_count": true, "last_event_seq": true, "created_at": true, "updated_at": true,
	"last_activity_at": true, "status_changed_at": true, "type": true, "priority": true, "tags": true,
	"requires_approval": true, "review_required": true, "custom": true,
	"flags": true, "attention": true, "available_operations": true, // derived at read, never stored (02#15, W6-01, ERG-2348)
}

func TestP01_AC5_EveryOtherFieldIsNullNeverAMadeUpDefault(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id, _, _, _ := fileWords(t, s, unique("P01 AC5"), "only words")
		_, task := api(t, http.MethodGet, "/tasks/"+id, nil, "")
		for name, v := range task {
			if !set[name] && v != nil {
				t.Errorf("%s: %s is %v; want null", s, name, v)
			}
		}
		if task["type"] != "task" || task["priority"] != "normal" || toJSON(t, task["tags"]) != "[]" || task["requires_approval"] != false ||
			task["review_required"] != false || toJSON(t, task["custom"]) != "{}" || str(task["created_by"]) == "" || task["status"] != "inbox" {
			t.Errorf("%s: the set fields are not Ergon's and the table's defaults: %v", s, task)
		}
	}
}
