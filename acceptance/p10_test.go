package acceptance_test

import (
	"maps"
	"net/http"
	"testing"
)

// P-10: add a note while the work is discussed (docs/requirements/producer.md). Each criterion runs
// through REST and through MCP, as P-14's agent (producerFor): the owner's write rate is spent.

// noteOver sends comment.add over one surface: "" and the comment, or the refusal's code and body.
func noteOver(t *testing.T, as, surface, task string, args map[string]any) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, as, http.MethodPost, "/tasks/"+task+"/comments", args)
		if status == http.StatusCreated {
			return "", body
		}
		return str(body["code"]), body
	}
	in := maps.Clone(args)
	in["task"] = task
	out, code := tool(t, mcpSessionAs(t, as), "comment_add", in)
	if c, ok := out["comment"].(map[string]any); ok && code == "" {
		return "", c
	}
	return code, out
}

// notesOf is the task's comments over one surface, oldest first.
func notesOf(t *testing.T, as, surface, task string) []map[string]any {
	t.Helper()
	var page map[string]any
	if surface == "rest" {
		var status int
		if status, page = apiAs(t, as, http.MethodGet, "/tasks/"+task+"/comments", nil); status != http.StatusOK {
			t.Fatalf("comment.list: %d %v", status, page)
		}
	} else {
		var code string
		if page, code = tool(t, mcpSessionAs(t, as), "comment_list", map[string]any{"task": task}); code != "" {
			t.Fatalf("comment_list: %s %v", code, page)
		}
	}
	items, _ := page["items"].([]any)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		c, _ := item.(map[string]any)
		out = append(out, c)
	}
	return out
}

func TestP10_AC1_ANoteAppearsWithItsAuthorTimeAndKindAfterTheOthers(t *testing.T) {
	as := producerFor(t)
	_, me := apiAs(t, as, http.MethodGet, "/actors/me", nil)
	actor, _ := me["actor"].(map[string]any)
	for _, s := range []string{"rest", "mcp"} {
		_, task := fileLinked(t, as, unique("P10 AC1"))
		for _, n := range []map[string]any{{"body": "First"}, {"kind": "decision", "body": "Second"}} {
			if code, out := noteOver(t, as, s, task, n); code != "" {
				t.Fatalf("%s: %v refused: %s %v", s, n, code, out)
			}
		}
		for _, over := range []string{"rest", "mcp"} {
			holdsTwoNotes(t, s+" over "+over, notesOf(t, as, over, task), actor["id"])
		}
	}
}

// holdsTwoNotes checks the note, then the decision, each with its author and time.
func holdsTwoNotes(t *testing.T, what string, got []map[string]any, author any) {
	t.Helper()
	if len(got) != 2 || got[0]["body"] != "First" || got[0]["kind"] != "note" || got[1]["body"] != "Second" || got[1]["kind"] != "decision" {
		t.Fatalf("%s: the task lists %v", what, got)
	}
	for _, c := range got {
		if c["author"] != author || str(c["created_at"]) == "" {
			t.Errorf("%s: %v lacks its author %v or its time", what, c, author)
		}
	}
}

func TestP10_AC2_AnUnknownKindOrAnEmptyBodyIsRefusedSayingWhy(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		_, task := fileLinked(t, as, unique("P10 AC2"))
		before := highWater(t)
		for _, c := range []struct {
			args  map[string]any
			field string
		}{
			{map[string]any{"kind": "question", "body": "Why?"}, "kind"},
			{map[string]any{"body": " "}, "body"},
			{map[string]any{"kind": "note"}, "body"},
		} {
			if code, out := noteOver(t, as, s, task, c.args); code != "validation_failed" || !namesField(out, c.field) {
				t.Errorf("%s, %v: %q %v; want validation_failed naming %s", s, c.args, code, out, c.field)
			}
		}
		if after := highWater(t); after != before || len(notesOf(t, as, s, task)) != 0 {
			t.Errorf("%s: a refused note wrote %d events", s, after-before)
		}
	}
}

func TestP10_AC3_ANoteOnADoneOrDroppedTaskIsAcceptedAndTheStatusStays(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		for _, end := range []struct {
			path, status string
			body         map[string]any
		}{
			{"/close", "done", map[string]any{"reason": "P10"}},
			{"/drop", "dropped", map[string]any{"resolution": "wont_do", "reason": "P10"}},
		} {
			_, task := fileLinked(t, as, unique("P10 AC3"))
			if code, out := apiAs(t, as, http.MethodPost, "/tasks/"+task+end.path, end.body); code != http.StatusOK {
				t.Fatalf("%s: %d %v", end.path, code, out)
			}
			if code, out := noteOver(t, as, s, task, map[string]any{"kind": "learned", "body": "Found later"}); code != "" {
				t.Fatalf("%s, a %s task: refused %s %v", s, end.status, code, out)
			}
			if _, got := apiAs(t, as, http.MethodGet, "/tasks/"+task, nil); got["status"] != end.status {
				t.Errorf("%s: the task is %v after the note; want %s", s, got["status"], end.status)
			}
		}
	}
}

func TestP10_AC4_ACorrectionIsANewNotePointingAtTheOldOneWhichStays(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		_, task := fileLinked(t, as, unique("P10 AC4"))
		_, old := noteOver(t, as, s, task, map[string]any{"body": "It runs on port 80"})
		code, fix := noteOver(t, as, s, task, map[string]any{"body": "It runs on port 8080", "reply_to": old["id"]})
		if code != "" || fix["reply_to"] != old["id"] {
			t.Fatalf("%s: the correction: %s %v", s, code, fix)
		}
		got := notesOf(t, as, s, task)
		if len(got) != 2 || got[0]["id"] != old["id"] || got[0]["body"] != "It runs on port 80" || got[1]["reply_to"] != old["id"] {
			t.Errorf("%s: the task lists %v; want the old note as it was, then the correction", s, got)
		}
	}
}
