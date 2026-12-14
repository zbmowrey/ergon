package acceptance_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

// P-20: confirm to the owner what was filed (docs/requirements/producer.md). Each criterion reads
// through REST and through MCP, as the transition tests' agent (transitionsFor): P-14's agent is at
// its write rate on CI.

// summaryOver reads task.get's summary view over one surface: "" and the view, or the refusal's
// code and body (REST's problem; MCP's tool error).
func summaryOver(t *testing.T, as, surface, task string) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, as, http.MethodGet, "/tasks/"+task+"?view=summary", nil)
		if status == http.StatusOK {
			return "", body
		}
		return str(body["code"]), body
	}
	out, code := tool(t, mcpSessionAs(t, as), "task_get", map[string]any{"task": task, "view": "summary"})
	return code, out
}

func TestP20_AC1_TheSummaryHoldsKeyTitleStatusPriorityLaneTheLastThreeNotesAndTheLink(t *testing.T) {
	as := transitionsFor(t)
	title := unique("P20 AC1")
	_, key := fileLinked(t, as, title)
	long := strings.Repeat("n", 300)
	for _, body := range []string{"one", "two", "three", long} {
		if code, out := noteOver(t, as, "rest", key, map[string]any{"body": body}); code != "" {
			t.Fatalf("comment.add: %s %v", code, out)
		}
	}
	for _, s := range []string{"rest", "mcp"} {
		code, got := summaryOver(t, as, s, key)
		if code != "" || got["key"] != key || got["title"] != title || got["status"] != "inbox" || got["priority"] != "normal" ||
			!strings.HasSuffix(str(got["url"]), "/t/"+key) {
			t.Fatalf("%s: %s %v", s, code, got)
		}
		if _, ok := got["lane"]; s == "rest" && !ok {
			t.Errorf("rest: the summary leaves out lane: %v", got)
		}
		if bodies := noteBodies(t, s, got); strings.Join(bodies, "|") != strings.Join([]string{"two", "three", long[:200] + "…"}, "|") {
			t.Errorf("%s: notes %v, want the last three, oldest first, cut to 200 characters", s, bodies)
		}
		if b, err := json.Marshal(got); err != nil || utf8.RuneCount(b) >= 1500 {
			t.Errorf("%s: %d characters, want under 1,500", s, utf8.RuneCount(b))
		}
	}
}

// noteBodies is the summary's notes' bodies, in order; each note must name its author, time and kind.
func noteBodies(t *testing.T, surface string, summary map[string]any) []string {
	t.Helper()
	notes, _ := summary["notes"].([]any)
	bodies := make([]string, 0, len(notes))
	for _, n := range notes {
		note, _ := n.(map[string]any)
		bodies = append(bodies, str(note["body"]))
		if str(note["author"]) == "" || str(note["created_at"]) == "" || note["kind"] != "note" {
			t.Errorf("%s: a note lacks its author, time or kind: %v", surface, note)
		}
	}
	return bodies
}

func TestP20_AC2_AnUnknownKeyIsNotFoundAndSuggestsTheClosestKeys(t *testing.T) {
	as := transitionsFor(t)
	_, key := fileLinked(t, as, unique("P20 AC2"))
	number := key[strings.LastIndex(key, "-")+1:]
	for _, s := range []string{"rest", "mcp"} {
		code, got := summaryOver(t, as, s, "NOPE-"+number)
		closest := got["closest"]
		if s == "mcp" {
			details, _ := got["details"].(map[string]any)
			closest = details["closest"]
		}
		keys, _ := closest.([]any)
		if code != "not_found" || len(keys) == 0 || len(keys) > 3 || keys[0] != key || !strings.Contains(str(got["detail"])+str(got["message"]), key) {
			t.Errorf("%s: %s %v; want not_found naming %s first among at most 3 closest keys", s, code, got, key)
		}
	}
}
