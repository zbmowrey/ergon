package acceptance_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// P-13: update a task as details emerge, without overwriting someone else
// (docs/requirements/producer.md). Each criterion runs through REST and through MCP.

// fileForUpdate files a task over REST and returns its id.
func fileForUpdate(t *testing.T, title string) string {
	t.Helper()
	code, body := api(t, http.MethodPost, "/tasks", map[string]any{"title": title, "project": "p13", "priority": "low"}, "")
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"])
}

// updateOver sends task.update over one surface: the REST answer's status and body, or the MCP
// tool's result and refusal code.
func updateOver(t *testing.T, surface, id string, args map[string]any) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := api(t, http.MethodPatch, "/tasks/"+id, args, "")
		if status == http.StatusOK {
			return "", body
		}
		return str(body["code"]), body
	}
	in := map[string]any{"task": id}
	maps.Copy(in, args)
	out, code := tool(t, mcpSession(t), "task_update", in)
	return code, out
}

func readTask(t *testing.T, id string) map[string]any {
	t.Helper()
	code, body := api(t, http.MethodGet, "/tasks/"+id, nil, "")
	if code != http.StatusOK {
		t.Fatalf("task.get: %d %v", code, body)
	}
	return body
}

func TestP13_AC1_OnlyTheNamedFieldsChangeAndTheHistoryKeepsEachWithWhoWhenWhy(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id := fileForUpdate(t, unique("P13 AC1"))
		was, before := readTask(t, id), highWater(t)
		code, out := updateOver(t, s, id, map[string]any{"priority": "high", "scope": "Only the parser.", "expected_version": 1, "reason": "the review found more"})
		if code != "" {
			t.Fatalf("%s: refused %s %v", s, code, out)
		}
		onlyMoved(t, s, was, readTask(t, id))
		events := eventsOf(t, before, id)
		if len(events) != 1 {
			t.Fatalf("%s: %d events, want 1", s, len(events))
		}
		e := events[0]
		if !hasChange(e, "priority", "low", "high") || !hasChange(e, "scope", nil, "Only the parser.") ||
			str(e["actor"]) == "" || str(e["occurred_at"]) == "" || e["reason"] != "the review found more" || e["action"] != "task.update" {
			t.Errorf("%s: the history lacks a field's old and new value, who, when or why: %v", s, e)
		}
	}
}

func TestP13_AC2_AStaleVersionIsAConflictWithTheCurrentVersionAndNothingIsWritten(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id := fileForUpdate(t, unique("P13 AC2"))
		if code, out := updateOver(t, s, id, map[string]any{"title": unique("P13 AC2 first"), "expected_version": 1}); code != "" {
			t.Fatalf("%s: the first writer was refused: %s %v", s, code, out)
		}
		before := highWater(t)
		code, out := updateOver(t, s, id, map[string]any{"priority": "high", "expected_version": 1})
		version, changed := out["current_version"], out["changed_fields"]
		if s == "mcp" {
			details, _ := out["details"].(map[string]any)
			version, changed = details["version"], details["changed_fields"]
		}
		if fields, _ := changed.([]any); code != "version_conflict" || num(version) != 2 || len(fields) != 1 || fields[0] != "title" {
			t.Errorf("%s: %s %v; want version_conflict carrying version 2 and the changed title", s, code, out)
		}
		if n := len(eventsOf(t, before, id)); n != 0 || readTask(t, id)["priority"] != "low" {
			t.Errorf("%s: the stale change wrote %d events or moved the priority", s, n)
		}
		if code, _ := updateOver(t, s, id, map[string]any{"priority": "high"}); code != map[string]string{"rest": "version_required", "mcp": "validation_failed"}[s] {
			t.Errorf("%s: a change with no version answered %q", s, code)
		}
	}
}

func TestP13_AC3_AChangeThatChangesNothingSucceedsAndWritesNothing(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		id := fileForUpdate(t, unique("P13 AC3"))
		before := highWater(t)
		code, out := updateOver(t, s, id, map[string]any{"project": "p13", "priority": "low", "expected_version": 1, "reason": "same again"})
		if code != "" {
			t.Fatalf("%s: refused %s %v", s, code, out)
		}
		if n := len(eventsOf(t, before, id)); n != 0 || num(readTask(t, id)["version"]) != 1 {
			t.Errorf("%s: no change wrote %d events or moved the version", s, n)
		}
		if changed, _ := out["changed"].([]any); s == "mcp" && (changed == nil || len(changed) != 0) {
			t.Errorf("mcp: changed %v, want an empty list", out["changed"])
		}
	}
}

func TestP13_AC4_AFieldAProducerMayNotSetIsRefusedByName(t *testing.T) {
	// The filer, the claim fields and the derived times (02#4).
	fields := map[string]any{
		"created_by": "00000000-0000-7000-8000-000000000001", "current_attempt_id": nil, "attempt_count": 3,
		"created_at": "2026-12-01T00:00:00Z", "ready_at": "2026-12-01T00:00:00Z", "closed_at": nil, "status": "done",
	}
	for _, s := range []string{"rest", "mcp"} {
		id := fileForUpdate(t, unique("P13 AC4"))
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			code, out := updateOver(t, s, id, map[string]any{name: fields[name], "expected_version": 1})
			if code != "field_not_writable" || !strings.Contains(toJSON(t, out), `"field":"`+name+`"`) {
				t.Errorf("%s, %s: %s %v; want field_not_writable naming the field", s, name, code, out)
			}
		}
		if num(readTask(t, id)["version"]) != 1 {
			t.Errorf("%s: a refused field moved the version", s)
		}
	}
}

// onlyMoved fails on a field other than priority and scope that moved; the version, the times
// that move with every event and the ordinal (OR-3: a new priority band) may.
func onlyMoved(t *testing.T, surface string, was, now map[string]any) {
	t.Helper()
	may := []string{"priority", "scope", "version", "updated_at", "last_activity_at", "last_event_seq", "ordinal"}
	for k, v := range was {
		if !slices.Contains(may, k) && toJSON(t, v) != toJSON(t, now[k]) {
			t.Errorf("%s: %s moved from %v to %v; only the named fields may change", surface, k, v, now[k])
		}
	}
}
