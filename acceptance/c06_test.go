package acceptance_test

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// C-06: read everything I need in one read (docs/requirements/consumer.md). Each criterion reads
// task.bundle over REST and over MCP, as an agent of its own. The clauses on questions, earlier
// attempts and a related task's last result are owed to phase 4, where questions and attempts are
// built (P2-e, decision W3-04a); so is a file over the size limit (attachment.upload, W3-05).

var (
	bundleOnce   sync.Once
	bundleSecret string
)

func bundler(t *testing.T) string {
	t.Helper()
	bundleOnce.Do(func() {
		caps := []string{"read", "produce"}
		_, bundleSecret = agent(t, slug("c06-bundler"), caps, caps)
	})
	return bundleSecret
}

// bundleOver reads task.bundle over one surface, with max_bytes when it is not 0: the refusal's
// code or "", and the answer.
func bundleOver(t *testing.T, surface, task string, maxBytes int) (string, map[string]any) {
	t.Helper()
	if surface == "mcp" {
		in := map[string]any{"task": task}
		if maxBytes != 0 {
			in["max_bytes"] = maxBytes
		}
		out, code := tool(t, mcpSessionAs(t, bundler(t)), "task_bundle", in)
		return code, out
	}
	path := "/tasks/" + task + "/bundle"
	if maxBytes != 0 {
		path += "?max_bytes=" + strconv.Itoa(maxBytes)
	}
	status, out := apiAs(t, bundler(t), http.MethodGet, path, nil)
	if status != http.StatusOK {
		return str(out["code"]), out
	}
	return "", out
}

// rowsOf is a section of an answer as rows; a section left out has none.
func rowsOf(answer map[string]any, section string) []map[string]any {
	list, _ := answer[section].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		row, _ := v.(map[string]any)
		out = append(out, row)
	}
	return out
}

// posted sends a write as the bundler, which must be created.
func posted(t *testing.T, path string, body map[string]any) {
	t.Helper()
	if code, out := apiAs(t, bundler(t), http.MethodPost, path, body); code != http.StatusCreated {
		t.Fatalf("POST %s: %d %v", path, code, out)
	}
}

func TestC06_AC1_OneReadHoldsTheContractTheWordsTheCommentsTheAttachmentsAndTheRelations(t *testing.T) {
	other := fileFor(t, bundler(t), map[string]any{"title": unique("C06 dependency")})
	fields := map[string]any{
		"title": unique("C06 AC1"), "owner_words": "Make it readable in one go.", "description": "The whole task.",
		"project": "c06", "repo": "zbmowrey/ergon",
	}
	for _, f := range contractFields {
		fields[f] = written(f)
	}
	body := maps.Clone(fields)
	body["tags"] = []string{"c06"}
	key := fileFor(t, bundler(t), body)
	posted(t, "/tasks/"+key+"/comments", map[string]any{"body": "first"})
	posted(t, "/tasks/"+key+"/comments", map[string]any{"body": "second"})
	posted(t, "/tasks/"+key+"/attachments", map[string]any{"kind": "link", "url": "https://example.com/c06", "title": "spec"})
	posted(t, "/links", map[string]any{"from": key, "to": other, "kind": "depends_on"})
	for _, s := range []string{"rest", "mcp"} {
		code, b := bundleOver(t, s, key, 0)
		if code != "" {
			t.Fatalf("%s: %s %v", s, code, b)
		}
		task, _ := b["task"].(map[string]any)
		for name, want := range fields {
			if task[name] != want {
				t.Errorf("%s: task.%s is %v, want %v", s, name, task[name], want)
			}
		}
		if tags, _ := task["tags"].([]any); !slices.Contains(tags, any("c06")) {
			t.Errorf("%s: tags %v", s, task["tags"])
		}
		checkContext(t, s, b, other)
	}
}

// checkContext: the two comments in order, the link attachment, and the dependency with its title
// and status.
func checkContext(t *testing.T, surface string, b map[string]any, dependency string) {
	t.Helper()
	comments, attachments, deps := rowsOf(b, "comments"), rowsOf(b, "attachments"), rowsOf(b, "dependencies")
	if len(comments) != 2 || comments[0]["body"] != "first" || comments[1]["body"] != "second" {
		t.Errorf("%s: comments %v", surface, comments)
	}
	if len(attachments) != 1 || attachments[0]["kind"] != "link" || attachments[0]["url"] != "https://example.com/c06" {
		t.Errorf("%s: attachments %v", surface, attachments)
	}
	if len(deps) != 1 || deps[0]["key"] != dependency || deps[0]["status"] != "inbox" || !strings.HasPrefix(str(deps[0]["title"]), "C06 dependency") {
		t.Errorf("%s: dependencies %v", surface, deps)
	}
}

func TestC06_AC2_TheReadKeepsToABudgetTheCallerMayRaiseAndSaysWhatWasCutInOrder(t *testing.T) {
	key := fileFor(t, bundler(t), map[string]any{"title": unique("C06 AC2"), "goal": "Never cut"})
	other := fileFor(t, bundler(t), map[string]any{"title": unique("C06 AC2 related")})
	posted(t, "/links", map[string]any{"from": key, "to": other, "kind": "related_to"})
	posted(t, "/tasks/"+key+"/attachments", map[string]any{"kind": "link", "url": "https://example.com/big", "title": "listed, never fetched"})
	for i := range 30 {
		posted(t, "/tasks/"+key+"/comments", map[string]any{"body": strconv.Itoa(i) + " " + strings.Repeat("long ", 200)})
	}
	for s, most := range map[string]int{"rest": 2 << 20, "mcp": 200 << 10} {
		code, b := bundleOver(t, s, key, 16384)
		if code != "" {
			t.Fatalf("%s at 16 KB: %s %v", s, code, b)
		}
		checkCuts(t, s, key, b)
		if code, b = bundleOver(t, s, key, 200<<10); code != "" || b["truncated"] != nil || len(rowsOf(b, "comments")) != 30 {
			t.Errorf("%s raised to 200 KB: %s, truncated %v", s, code, b["truncated"])
		}
		if code, b = bundleOver(t, s, key, most+1); code != "validation_failed" || !strings.Contains(toJSON(t, b), "max_bytes") {
			t.Errorf("%s over the cap: %s %v", s, code, b)
		}
	}
}

// checkCuts: at 16 KB the oldest comments are cut down to the latest 20, then the links, in that
// order, each with where to read the rest; the goal and the attachment, listed with its address,
// stay.
func checkCuts(t *testing.T, surface, key string, b map[string]any) {
	t.Helper()
	cuts, comments, attachments := rowsOf(b, "truncated"), rowsOf(b, "comments"), rowsOf(b, "attachments")
	if len(cuts) != 2 || cuts[0]["section"] != "comments" || cuts[1]["section"] != "links" || !strings.Contains(str(cuts[0]["fetch"]), key) {
		t.Errorf("%s: the cuts are not in the fixed order with where to read the rest: %v", surface, cuts)
	}
	if len(comments) != 20 || !strings.HasPrefix(str(comments[19]["body"]), "29 ") || b["links"] != nil {
		t.Errorf("%s: %d comments kept, the latest %q; links %v", surface, len(comments), str(comments[len(comments)-1]["body"])[:3], b["links"])
	}
	if task, _ := b["task"].(map[string]any); task["goal"] != "Never cut" || len(attachments) != 1 || attachments[0]["url"] != "https://example.com/big" {
		t.Errorf("%s: the goal or the attachment's address was cut: %v %v", surface, task["goal"], attachments)
	}
}

func TestC06_AC3_ATaskThatDoesNotExistIsNotFound(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		if code, out := bundleOver(t, s, "ERG-999999", 0); code != "not_found" {
			t.Errorf("%s: %s %v; want not_found", s, code, out)
		}
	}
}

func TestC06_AC4_AnOwnerEditAfterMyReadShowsWithTheNewVersion(t *testing.T) {
	key := fileFor(t, bundler(t), map[string]any{"title": unique("C06 AC4"), "goal": "before"})
	for _, s := range []string{"rest", "mcp"} {
		_, b := bundleOver(t, s, key, 0)
		task, _ := b["task"].(map[string]any)
		v := num(task["version"])
		goal := "after " + s + " " + time.Now().Format(time.RFC3339Nano)
		if status, out := api(t, http.MethodPatch, "/tasks/"+key, map[string]any{"goal": goal, "expected_version": v}, ""); status != http.StatusOK {
			t.Fatalf("%s: the owner's edit: %d %v", s, status, out)
		}
		_, b = bundleOver(t, s, key, 0)
		if task, _ = b["task"].(map[string]any); task["goal"] != goal || num(task["version"]) != v+1 {
			t.Errorf("%s: goal %v version %v; want %q and %v", s, task["goal"], task["version"], goal, v+1)
		}
	}
}
