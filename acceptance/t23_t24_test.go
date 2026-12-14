package acceptance_test

import (
	"maps"
	"net/http"
	"testing"
)

// T-23 (task.close) and T-24 (task.reopen), the transitions no story owns (11#5, W2-24): closing a
// task without an attempt, and reopening it. Each runs through REST and through MCP, as P-14's
// Producer agent (producerFor), so its writes leave the owner's rate, which the suite all but spends,
// to the rest of it (W2-15h).

// mover is an agent's secret and the surface it calls.
type mover struct{ as, surface string }

// move sends a status move (close, reopen or drop) over the mover's surface: "" and the task as
// REST answers it or the tool's TaskRef, or the refusal's code and body.
func (m mover) move(t *testing.T, op, key string, args map[string]any) (string, map[string]any) {
	t.Helper()
	as := m.as
	if m.surface == "rest" {
		status, body := apiAs(t, as, http.MethodPost, "/tasks/"+key+"/"+op, args)
		if status == http.StatusOK {
			return "", body
		}
		return str(body["code"]), body
	}
	in := map[string]any{"task": key}
	maps.Copy(in, args)
	out, code := tool(t, mcpSessionAs(t, as), "task_"+op, in)
	if task, ok := out["task"].(map[string]any); ok && code == "" {
		return "", task
	}
	return code, out
}

func fileMovable(t *testing.T, as string, fields map[string]any) (string, string) {
	t.Helper()
	code, body := apiAs(t, as, http.MethodPost, "/tasks", fields)
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"]), str(body["key"])
}

func TestT23_ACloseWithoutAnAttemptIsDoneWithItsReason(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("T23 close")})
		if code, out := (mover{as, s}).move(t, "close", key, map[string]any{}); code != "validation_failed" {
			t.Errorf("%s: a close with no reason: %s %v", s, code, out)
		}
		before := highWater(t)
		if code, out := (mover{as, s}).move(t, "close", key, map[string]any{"reason": "done outside Ergon"}); code != "" || out["status"] != "done" {
			t.Fatalf("%s: task.close: %s %v", s, code, out)
		}
		task := readTask(t, id)
		if task["resolution"] != "completed" || task["closed_at"] == nil || task["result_attempt_id"] != nil || task["status_note"] != "done outside Ergon" {
			t.Errorf("%s: the closed task: %v", s, task)
		}
		events := eventsOf(t, before, id)
		if len(events) != 1 || events[0]["action"] != "task.close" || events[0]["from_status"] != "inbox" || events[0]["to_status"] != "done" ||
			events[0]["reason"] != "done outside Ergon" {
			t.Errorf("%s: want one task.close event from inbox to done with the reason: %v", s, events)
		}
	}
}

func TestT23_T24_AClosedTaskChangesStatusOnlyThroughReopen(t *testing.T) {
	as := producerFor(t)
	allowed := map[string]func(map[string]any) any{
		"rest": func(out map[string]any) any { return out["allowed_operations"] },
		"mcp":  func(out map[string]any) any { d, _ := out["details"].(map[string]any); return d["allowed"] },
	}
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("T23 closed")})
		if code, out := (mover{as, s}).move(t, "close", key, map[string]any{"reason": "done"}); code != "" {
			t.Fatalf("%s: task.close: %s %v", s, code, out)
		}
		before := highWater(t)
		onlyReopen(t, mover{as, s}, key, allowed[s])
		if status, body := apiAs(t, as, http.MethodPatch, "/tasks/"+key, map[string]any{"status": "inbox", "expected_version": 2}); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: task.update of the status: %d %v", s, status, body)
		}
		if n := len(eventsOf(t, before, id)); n != 0 || readTask(t, id)["status"] != "done" {
			t.Errorf("%s: the refused moves wrote %d events or moved the task", s, n)
		}
		if code, out := (mover{as, s}).move(t, "reopen", key, map[string]any{}); code != "" || out["status"] != "inbox" {
			t.Errorf("%s: task.reopen: %s %v", s, code, out)
		}
	}
}

// onlyReopen holds a done task's close and drop to invalid_transition, allowing reopen alone.
func onlyReopen(t *testing.T, m mover, key string, allowed func(map[string]any) any) {
	t.Helper()
	for op, args := range map[string]map[string]any{"close": {"reason": "again"}, "drop": {"resolution": "obsolete", "reason": "gone"}} {
		code, out := m.move(t, op, key, args)
		if list, _ := allowed(out).([]any); code != "invalid_transition" || len(list) != 1 {
			t.Errorf("%s: %s of a done task: %s %v; want invalid_transition allowing reopen alone", m.surface, op, code, out)
		}
	}
}

func TestT24_AReopenClearsTheCloseAndGoesToReadyWhenAskedAndTheRuleHolds(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("T24 reopen"), "goal": "g", "lane": "any"})
		if code, out := (mover{as, s}).move(t, "drop", key, map[string]any{"resolution": "obsolete", "reason": "not now"}); code != "" {
			t.Fatalf("%s: task.drop: %s %v", s, code, out)
		}
		before := highWater(t)
		if code, out := (mover{as, s}).move(t, "reopen", key, map[string]any{"ready": true, "reason": "needed after all"}); code != "" || out["status"] != "ready" {
			t.Fatalf("%s: task.reopen ready: %s %v", s, code, out)
		}
		task := readTask(t, id)
		if task["resolution"] != nil || task["closed_at"] != nil || task["status_reason"] != "reopened" {
			t.Errorf("%s: the reopened task keeps what the drop set: %v", s, task)
		}
		if events := eventsOf(t, before, id); len(events) != 1 || events[0]["from_status"] != "dropped" || events[0]["to_status"] != "ready" {
			t.Errorf("%s: want one task.reopen event from dropped to ready: %v", s, events)
		}
		_, bare := fileMovable(t, as, map[string]any{"title": unique("T24 bare")})
		(mover{as, s}).move(t, "close", bare, map[string]any{"reason": "done"})
		if code, out := (mover{as, s}).move(t, "reopen", bare, map[string]any{"ready": true}); code != "" || out["status"] != "inbox" {
			t.Errorf("%s: reopening as ready a task the rule fails: %s %v; want inbox", s, code, out)
		}
	}
}
