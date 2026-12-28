package acceptance_test

import (
	"net/http"
	"sync"
	"testing"
)

// T-04 (task.unready), T-20 (task.block), T-21 (task.unblock) and T-14 (a declined approval), the
// phase 2 transitions no story's test drives (11#5, W2-38). Each runs through REST and MCP as an agent
// of its own (transitionsFor): P-14's Producer agent is at its write rate, and the owner's is near it.

var (
	transitionsOnce   sync.Once
	transitionsSecret string
)

// transitionsFor is the transition tests' agent, made once (two owner writes); it holds relay to
// send the owner's decline (W2-35c).
func transitionsFor(t *testing.T) string {
	t.Helper()
	transitionsOnce.Do(func() {
		caps := []string{"read", "produce", "relay"}
		_, transitionsSecret = agent(t, slug("transitions"), caps, caps)
	})
	return transitionsSecret
}

func TestT04_AReadyTaskGoesBackToInbox(t *testing.T) {
	as := transitionsFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("T04 unready"), "goal": "g", "lane": "any"})
		m := mover{as, s}
		if code, out := m.move(t, "unready", key, map[string]any{}); code != "invalid_transition" {
			t.Errorf("%s: unreadying an inbox task: %s %v", s, code, out)
		}
		if code, out := m.move(t, "ready", key, map[string]any{}); code != "" {
			t.Fatalf("%s: task.ready: %s %v", s, code, out)
		}
		before := highWater(t)
		if code, out := m.move(t, "unready", key, map[string]any{"reason": "not yet"}); code != "" || out["status"] != "inbox" {
			t.Fatalf("%s: task.unready: %s %v", s, code, out)
		}
		if task := readTask(t, id); task["status_reason"] != "unreadied" || task["status_note"] != "not yet" {
			t.Errorf("%s: the unreadied task: %v", s, task)
		}
		if events := eventsOf(t, before, id); len(events) != 1 || events[0]["from_status"] != "ready" || events[0]["to_status"] != "inbox" {
			t.Errorf("%s: want one event from ready to inbox: %v", s, events)
		}
	}
}

func TestT20_ABlockKeepsItsReasonCodeAndWhatTheTaskWaitsFor(t *testing.T) {
	as := transitionsFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("T20 block")})
		m := mover{as, s}
		for _, bad := range []map[string]any{{}, {"reason": "why", "reason_code": "later"}} {
			if code, out := m.move(t, "block", key, bad); code != "validation_failed" {
				t.Errorf("%s: task.block %v: %s %v", s, bad, code, out)
			}
		}
		before := highWater(t)
		args := map[string]any{"reason": "the worker went quiet", "reason_code": "no_response", "blocked_on": "a reply"}
		if code, out := m.move(t, "block", key, args); code != "" || out["status"] != "blocked" {
			t.Fatalf("%s: task.block: %s %v", s, code, out)
		}
		task := readTask(t, id)
		if task["status_reason"] != "no_response" || task["blocked_on"] != "a reply" || task["resume_status"] != "inbox" || task["status_note"] != "the worker went quiet" {
			t.Errorf("%s: the blocked task: %v", s, task)
		}
		if events := eventsOf(t, before, id); len(events) != 1 || events[0]["from_status"] != "inbox" || events[0]["to_status"] != "blocked" {
			t.Errorf("%s: want one event from inbox to blocked: %v", s, events)
		}
	}
}

// T-21: a task blocked from ready goes back to ready while the ready rule holds, and to inbox once
// it does not (here its goal was taken away while blocked); unblocking clears blocked_on.
func TestT21_AnUnblockedTaskIsReadyOnlyWhileTheReadyRuleHolds(t *testing.T) {
	as := transitionsFor(t)
	for _, s := range []string{"rest", "mcp"} {
		unblockAfter(t, mover{as, s}, false)
		unblockAfter(t, mover{as, s}, true)
	}
}

// unblockAfter readies and blocks a task, takes its goal away while blocked when asked, unblocks it
// and checks where it went.
func unblockAfter(t *testing.T, m mover, dropGoal bool) {
	t.Helper()
	id, key := fileMovable(t, m.as, map[string]any{"title": unique("T21 unblock"), "goal": "g", "lane": "any"})
	if code, out := m.move(t, "ready", key, map[string]any{}); code != "" {
		t.Fatalf("%s: task.ready: %s %v", m.surface, code, out)
	}
	if code, out := m.move(t, "block", key, map[string]any{"reason": "T21", "blocked_on": "a reply"}); code != "" {
		t.Fatalf("%s: task.block: %s %v", m.surface, code, out)
	}
	want := "ready"
	if dropGoal {
		want = "inbox"
		if status, body := apiAs(t, m.as, http.MethodPatch, "/tasks/"+key, map[string]any{"goal": nil, "expected_version": readTask(t, id)["version"]}); status != http.StatusOK {
			t.Fatalf("%s: taking the goal away: %d %v", m.surface, status, body)
		}
	}
	if code, out := m.move(t, "unblock", key, map[string]any{}); code != "" || out["status"] != want {
		t.Errorf("%s: task.unblock (goal dropped %v): %s %v; want %s", m.surface, dropGoal, code, out, want)
	}
	if task := readTask(t, id); task["status_reason"] != "unblocked" || task["blocked_on"] != nil || task["resume_status"] != nil {
		t.Errorf("%s: the unblocked task: %v", m.surface, task)
	}
}

// T-14: the owner's decline, relayed, sends the waiting task to inbox with the owner's note.
func TestT14_ADeclinedApprovalSendsTheTaskToInbox(t *testing.T) {
	as := transitionsFor(t)
	for _, s := range []string{"rest", "mcp"} {
		id, key := fileMovable(t, as, map[string]any{"title": unique("T14 decline"), "goal": "g", "lane": "any", "requires_approval": true})
		m := mover{as, s}
		if code, out := m.move(t, "ready", key, map[string]any{}); code != "" || out["status"] != "needs_owner" {
			t.Fatalf("%s: task.ready: %s %v", s, code, out)
		}
		args := map[string]any{"decision": "declined", "note": "not this week", "expected_version": readTask(t, id)["version"], "on_behalf_of": "owner"}
		if code, out := m.move(t, "decide_approval", key, args); code != "" || out["status"] != "inbox" {
			t.Fatalf("%s: a declined approval: %s %v", s, code, out)
		}
		if task := readTask(t, id); task["status_reason"] != "approval_declined" || task["status_note"] != "not this week" || task["approved_at"] != nil {
			t.Errorf("%s: the declined task: %v", s, task)
		}
	}
}
