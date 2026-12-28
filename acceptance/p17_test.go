package acceptance_test

import (
	"net/http"
	"slices"
	"testing"
)

// P-17: the Producer marks a task ready (T-02), is told each unmet condition of the ready rule, and
// a task needing approval waits for the owner (T-03, AP-1). AP-3 (T-25): a change to an approved
// contract sends a ready task back to the owner. Each runs through REST and MCP as P-14's Producer
// agent (producerFor), which also relays the owner's decision, so no owner write is spent (W2-35c).

func TestP17_AC1_AReadyTaskRecordsWhenItBecameReady(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("P17 ready"), "goal": "ship it", "lane": "any"})
		before := highWater(t)
		if code, out := (mover{as, s}).move(t, "ready", key, map[string]any{}); code != "" || out["status"] != "ready" {
			t.Fatalf("%s: task.ready: %s %v", s, code, out)
		}
		if task := readTask(t, id); task["ready_at"] == nil || task["first_ready_at"] == nil {
			t.Errorf("%s: the ready task has no ready_at: %v", s, task)
		}
		if events := eventsOf(t, before, id); len(events) != 1 || events[0]["from_status"] != "inbox" || events[0]["to_status"] != "ready" {
			t.Errorf("%s: want one event from inbox to ready: %v", s, events)
		}
	}
}

func TestP17_AC2_AnUnreadyTaskIsRefusedWithEachUnmetCondition(t *testing.T) {
	as := producerFor(t)
	missing := map[string]func(map[string]any) any{
		"rest": func(out map[string]any) any { return out["missing"] },
		"mcp":  func(out map[string]any) any { d, _ := out["details"].(map[string]any); return d["missing"] },
	}
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("P17 bare")})
		code, out := (mover{as, s}).move(t, "ready", key, map[string]any{})
		got, _ := missing[s](out).([]any)
		if code != "not_ready" || !slices.Equal(got, []any{"goal", "lane"}) {
			t.Errorf("%s: readying a task with no goal or lane: %s %v; want not_ready missing goal and lane", s, code, out)
		}
		if task := readTask(t, id); task["status"] != "inbox" {
			t.Errorf("%s: the refused task moved: %v", s, task)
		}
	}
}

func TestP17_AC3_ATaskNeedingApprovalWaitsForTheOwner(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("P17 approval"), "goal": "g", "lane": "any", "requires_approval": true})
		if code, out := (mover{as, s}).move(t, "ready", key, map[string]any{}); code != "" || out["status"] != "needs_owner" {
			t.Fatalf("%s: task.ready of a task needing approval: %s %v", s, code, out)
		}
		if task := readTask(t, id); task["status_reason"] != "approval" || task["resume_status"] != "ready" || task["ready_at"] != nil {
			t.Errorf("%s: the waiting task: %v", s, task)
		}
	}
}

// The owner's approval, relayed, makes the waiting task ready; a changed goal then clears the
// approval and sends it back to needs_owner (AP-2, AP-3, T-13, T-25).
func TestP17_AP3_AChangedApprovedContractGoesBackToTheOwner(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("P17 AP-3"), "goal": "g", "lane": "any", "requires_approval": true})
		m := mover{as, s}
		if code, out := m.move(t, "ready", key, map[string]any{}); code != "" {
			t.Fatalf("%s: task.ready: %s %v", s, code, out)
		}
		if code, out := m.move(t, "decide_approval", key, map[string]any{"decision": "approved", "note": "go", "expected_version": readTask(t, id)["version"], "on_behalf_of": "owner"}); code != "" || out["status"] != "ready" {
			t.Fatalf("%s: task.decide_approval: %s %v", s, code, out)
		}
		task := readTask(t, id)
		if task["approved_at"] == nil {
			t.Fatalf("%s: the approved task: %v", s, task)
		}
		status, body := apiAs(t, as, http.MethodPatch, "/tasks/"+key, map[string]any{"goal": "another goal", "expected_version": task["version"]})
		if task = readTask(t, id); status != http.StatusOK || task["status"] != "needs_owner" || task["approved_at"] != nil || task["status_reason"] != "approval" {
			t.Errorf("%s: a changed goal: %d %v; the task %v", s, status, body, task)
		}
	}
}
