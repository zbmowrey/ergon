package acceptance_test

import (
	"net/http"
	"slices"
	"testing"
)

// P-18: close a task that will not be worked (docs/requirements/producer.md), criteria 1 to 3;
// criterion 4 needs a held task (phase 4, P2-d). Each criterion runs through REST and MCP, as P-14's
// Producer agent, so its writes spend neither the owner's rate nor owner writes to make an agent.

func dropperFor(t *testing.T) string {
	t.Helper()
	return producerFor(t)
}

// dropOver sends task.drop over one surface: "" and the task (REST) or the tool's result (MCP), or
// the refusal's code and body.
func dropOver(t *testing.T, as, surface, task string, args map[string]any) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, as, http.MethodPost, "/tasks/"+task+"/drop", args)
		if status == http.StatusOK {
			return "", body
		}
		return str(body["code"]), body
	}
	args["task"] = task
	out, code := tool(t, mcpSessionAs(t, as), "task_drop", args)
	return code, out
}

// fileTagged files a task with fields and one tag of its own, and returns its id and key.
func fileTagged(t *testing.T, as, tag string, fields map[string]any) (string, string) {
	t.Helper()
	fields["tags"] = []string{tag}
	code, body := apiAs(t, as, http.MethodPost, "/tasks", fields)
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"]), str(body["key"])
}

// tagListed is the keys task.list gives for a tag, with closed tasks when asked.
func tagListed(t *testing.T, as, tag string, closed bool) []string {
	t.Helper()
	path := "/tasks?tag=" + tag
	if closed {
		path += "&include_closed=true"
	}
	code, body := apiAs(t, as, http.MethodGet, path, nil)
	if code != http.StatusOK {
		t.Fatalf("task.list: %d %v", code, body)
	}
	items, _ := body["items"].([]any)
	keys := make([]string, 0, len(items))
	for _, it := range items {
		row, _ := it.(map[string]any)
		keys = append(keys, str(row["key"]))
	}
	return keys
}

func TestP18_AC1_ADroppedTaskHasItsResolutionAndLeavesTheOpenLists(t *testing.T) {
	as := dropperFor(t)
	for _, c := range []struct{ surface, resolution string }{
		{"rest", "wont_do"}, {"rest", "superseded"}, {"mcp", "obsolete"}, {"mcp", "duplicate"},
	} {
		tag := slug("p18-ac1")
		id, key := fileTagged(t, as, tag, map[string]any{"title": unique("P18 AC1")})
		args := map[string]any{"resolution": c.resolution, "reason": "not needed"}
		var other string
		if c.resolution == "superseded" || c.resolution == "duplicate" {
			_, other = fileTagged(t, as, tag, map[string]any{"title": unique("P18 AC1 other")})
			args["other_task"] = other
		}
		if code, out := dropOver(t, as, c.surface, key, args); code != "" {
			t.Fatalf("%s %s: refused %s %v", c.surface, c.resolution, code, out)
		}
		what := c.surface + " " + c.resolution
		_, got := apiAs(t, as, http.MethodGet, "/tasks/"+id+"?include=links", nil)
		if got["status"] != "dropped" || got["resolution"] != c.resolution || got["status_note"] != "not needed" || got["closed_at"] == nil {
			t.Errorf("%s: the task reads %v %v %v", what, got["status"], got["resolution"], got["status_note"])
		}
		if open := tagListed(t, as, tag, false); slices.Contains(open, key) {
			t.Errorf("%s: the open list still holds %s: %v", what, key, open)
		}
		links, _ := got["links"].([]any)
		want := map[string][]any{"duplicate": {"duplicate_of", key, other}, "superseded": {"supersedes", other, key}}[c.resolution]
		holdsDropLink(t, what, links, want)
	}
}

// holdsDropLink holds a dropped task's links to the one want names (kind, from key, to key), or to
// none when want is nil.
func holdsDropLink(t *testing.T, what string, links []any, want []any) {
	t.Helper()
	var got []any
	for _, l := range links {
		m, _ := l.(map[string]any)
		got = append(got, m["kind"], m["from_task"], m["to_task"])
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: the links read %v; want %v", what, got, want)
	}
}

func TestP18_AC2_DuplicateOrSupersededWithNoOtherTaskIsRefused(t *testing.T) {
	as := dropperFor(t)
	for _, s := range []string{"rest", "mcp"} {
		for _, resolution := range []string{"duplicate", "superseded"} {
			id, key := fileTagged(t, as, slug("p18-ac2"), map[string]any{"title": unique("P18 AC2")})
			before := highWater(t)
			code, out := dropOver(t, as, s, key, map[string]any{"resolution": resolution, "reason": "filed twice"})
			if code != "validation_failed" || !namesField(out, "other_task") {
				t.Errorf("%s %s: %s %v; want validation_failed naming other_task", s, resolution, code, out)
			}
			if after := highWater(t); after != before {
				t.Errorf("%s %s: the refused drop wrote %d events", s, resolution, after-before)
			}
			if _, got := apiAs(t, as, http.MethodGet, "/tasks/"+id, nil); got["status"] != "inbox" {
				t.Errorf("%s %s: the task is %v", s, resolution, got["status"])
			}
		}
	}
}

func TestP18_AC3_AClosedTaskIsFoundWithItsWordsNotesAndHistory(t *testing.T) {
	as := dropperFor(t)
	for _, s := range []string{"rest", "mcp"} {
		tag := slug("p18-ac3")
		words, notes := "Keep this exactly: "+unique("P18"), "Why it was filed."
		id, key := fileTagged(t, as, tag, map[string]any{"title": unique("P18 AC3"), "owner_words": words, "description": notes})
		if code, out := dropOver(t, as, s, key, map[string]any{"resolution": "wont_do", "reason": "not now"}); code != "" {
			t.Fatalf("%s: refused %s %v", s, code, out)
		}
		if closed := tagListed(t, as, tag, true); !slices.Equal(closed, []string{key}) {
			t.Errorf("%s: task.list with closed tasks gives %v; want %s", s, closed, key)
		}
		_, got := apiAs(t, as, http.MethodGet, "/tasks/"+id, nil)
		if got["owner_words"] != words || got["description"] != notes || got["deleted_at"] != nil {
			t.Errorf("%s: the task reads %v / %v / deleted %v", s, got["owner_words"], got["description"], got["deleted_at"])
		}
		_, history := apiAs(t, as, http.MethodGet, "/tasks/"+id+"/history", nil)
		items, _ := history["items"].([]any)
		var actions []string
		for _, it := range items {
			e, _ := it.(map[string]any)
			actions = append(actions, str(e["action"]))
		}
		if !slices.Equal(actions, []string{"task.create", "task.drop"}) {
			t.Errorf("%s: the history holds %v", s, actions)
		}
	}
}

// PC-4 (ERG-2372): on PostgreSQL too, a cascade drops the open tasks below the parent, deepest
// first. The tree is filed in one write: the producer's rate is all but spent.
func TestCascadeDropsTheOpenTreeOverBothSurfaces(t *testing.T) {
	as := dropperFor(t)
	for surface, member := range map[string]string{"rest": "cascaded", "mcp": "dropped_children"} {
		tag := slug("cascade")
		item := func(name string, more map[string]any) map[string]any {
			more["local_name"], more["title"], more["tags"] = name, unique("cascade "+name), []string{tag}
			return more
		}
		code, filed := apiAs(t, as, http.MethodPost, "/tasks/create_batch", map[string]any{"items": []any{
			item("parent", map[string]any{}), item("kid", map[string]any{"parent": "@parent"}), item("grandkid", map[string]any{"parent": "@kid"}),
		}})
		rows, _ := filed["items"].([]any)
		if code != http.StatusCreated || len(rows) != 3 {
			t.Fatalf("task.create_batch: %d %v", code, filed)
		}
		refused, out := dropOver(t, as, surface, keyIn(rows[0]), map[string]any{"resolution": "obsolete", "reason": "not needed", "cascade": true})
		below, _ := out[member].([]any)
		if refused != "" || len(below) != 2 || keyIn(below[0]) != keyIn(rows[2]) || keyIn(below[1]) != keyIn(rows[1]) {
			t.Errorf("%s: refused %q, dropped %v of %v", surface, refused, below, rows)
		}
		if open := tagListed(t, as, tag, false); len(open) != 0 {
			t.Errorf("%s: still open: %v", surface, open)
		}
	}
}

// keyIn is a task's key in a list: the key itself, or a row that holds it.
func keyIn(v any) string {
	if row, ok := v.(map[string]any); ok {
		v = row["key"]
	}
	return str(v)
}

// namesField says a refusal names the field: REST's problem in errors, MCP's tool error in details.
func namesField(out map[string]any, field string) bool {
	if details, ok := out["details"].(map[string]any); ok {
		out = details
	}
	for _, list := range []string{"errors", "fields"} {
		if mentions(map[string]any{"errors": out[list]}, field) {
			return true
		}
	}
	return false
}
