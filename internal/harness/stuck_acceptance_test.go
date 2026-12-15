package harness_test

import (
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Stuck as data (C-13 criteria 2 and 3, S-13 criterion 2; W4-09) on REST and on MCP, on the same
// fresh core per surface as the queue's. The dispatcher claims for the worker slot worker-1; the
// nudges and the give-up are the dispatcher's calls (CL-12).

// dispatcher is a token of an actor that claims for others, probes and nudges them and gives up on
// them: read, consume, produce and dispatch.
func (c *consumerOn) dispatcher(handle string) string {
	caps := []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapConsume, domain.CapDispatch}
	return harness.Token(c.t, c.s.h, handle, caps, caps)
}

// claimedFor is a claim by the dispatcher for the worker slot: the attempt's id and its task's key.
func (c *consumerOn) claimedFor(dispatcher string) (id, key string) {
	c.t.Helper()
	c.workerToken = c.worker()
	c.ready("quiet work", "opus", nil)
	o, got := c.claim(dispatcher, map[string]any{"lane": "opus", "holder": "worker-1"})
	if !o.Accepted {
		c.t.Fatalf("claim for worker-1: %+v %v", o, got)
	}
	return text(got, "attempt", "id"), text(got, "task", "key")
}

// nudged is a nudge that must be accepted: the count it answers and the time it was sent.
func (c *consumerOn) nudged(token, id string, args map[string]any, count float64, sent time.Time) {
	c.t.Helper()
	o, got := c.nudge(token, id, args)
	if !o.Accepted || at(got, "attempt", "nudge_count") != count || !atTime(c.t, got, "attempt", "last_nudge_at").Equal(sent) {
		c.t.Fatalf("nudge %v: %+v %v", args, o, got)
	}
}

func (c *consumerOn) nudge(token, id string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	return c.attempt(token, ops.OpAttemptNudge, id, args)
}

// C-13 criterion 2: given a late claim, a probe or a nudge is stored on the task with its time, and
// the count of nudges on the attempt is visible.
func TestC13_AC2_AProbeOrANudgeIsStoredWithItsTimeAndCounted(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		d := c.dispatcher("conductor")
		id, key := c.claimedFor(d)
		c.s.h.Clock.Advance(11 * time.Minute)
		if o, got := c.attemptGet(id); !o.Accepted || at(got, "lease_state") != "late" || at(got, "nudge_count") != float64(0) {
			t.Fatalf("a late claim with no nudges: %+v %v", o, got)
		}
		first := c.s.h.Clock.Now()
		c.nudged(d, id, map[string]any{"kind": "probe"}, 1, first)
		c.s.h.Clock.Advance(time.Minute)
		c.nudged(d, id, map[string]any{"kind": "nudge", "note": "continue"}, 2, first.Add(time.Minute))
		if _, read := c.attemptGet(id); at(read, "nudge_count") != float64(2) || at(read, "lease_state") != "late" {
			t.Errorf("attempt.get after two nudges: %v", read)
		}
		nudgeEvents(t, c, key, first)
		nudgeRefusals(t, c, d, id)
	})
}

// nudgeEvents: the two nudges are events of the task, with kind, note and time.
func nudgeEvents(t *testing.T, c *consumerOn, key string, first time.Time) {
	t.Helper()
	page, err := c.s.h.ListEvents(c.ctx, acceptOwner, ops.EventFilter{Task: &key, Action: new(ops.OpAttemptNudge)})
	if err != nil || len(page.Events) != 2 {
		t.Fatalf("the nudges are events of the task: %v %v", err, page.Events)
	}
	if e := page.Events[1]; *e.Reason != "nudge: continue" || *page.Events[0].Reason != "probe" || !e.OccurredAt.Equal(first.Add(time.Minute)) {
		t.Errorf("the events carry kind, note and time: %+v %+v", page.Events[0], e)
	}
}

// nudgeRefusals: only the dispatcher that claimed it may nudge, with a kind of probe or nudge, and
// an ended attempt is over.
func nudgeRefusals(t *testing.T, c *consumerOn, d, id string) {
	t.Helper()
	for name, want := range map[string]struct {
		token string
		args  map[string]any
		code  domain.Code
	}{
		"a bad kind":         {d, map[string]any{"kind": "shout"}, domain.CodeValidationFailed},
		"no kind":            {d, map[string]any{"note": "hello"}, domain.CodeValidationFailed},
		"an empty note":      {d, map[string]any{"kind": "probe", "note": ""}, domain.CodeValidationFailed},
		"the worker":         {c.token, map[string]any{"kind": "probe"}, domain.CodeForbidden},
		"another dispatcher": {c.dispatcher("other"), map[string]any{"kind": "probe"}, domain.CodeForbidden},
	} {
		if o, _ := c.nudge(want.token, id, want.args); o.Accepted || o.Code != string(want.code) {
			t.Errorf("%s: %+v, want %s", name, o, want.code)
		}
	}
	if o, got := c.attemptGet(id); !o.Accepted || at(got, "nudge_count") != float64(2) {
		t.Errorf("refused nudges count for nothing: %+v %v", o, got)
	}
	if o, _ := c.attempt(d, ops.OpAttemptRelease, id, map[string]any{"reason": "enough"}); !o.Accepted {
		t.Fatalf("release: %+v", o)
	}
	if o, _ := c.nudge(d, id, map[string]any{"kind": "probe"}); o.Accepted || o.Code != string(domain.CodeAttemptEnded) {
		t.Errorf("a nudge of an ended attempt: %+v", o)
	}
}

// block is task.block as the dispatcher.
func (c *consumerOn) block(token, key string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	body := map[string]any{"task": key}
	maps.Copy(body, args)
	return c.s.ask(c.t, token, call{op: ops.OpTaskBlock, method: http.MethodPost, path: "/tasks/" + key + "/block", body: jsonBody(args), args: body, key: c.key()})
}

// C-13 criterion 3: given two nudges on one attempt and no heartbeat since, when the dispatcher
// gives up, the task is blocked with no_response and the attempt ends. Giving up is the
// dispatcher's call: Ergon blocks nothing by itself (CL-12).
func TestC13_AC3_GivingUpBlocksTheTaskWithNoResponseAndEndsTheAttempt(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		d := c.dispatcher("conductor")
		id, key := c.claimedFor(d)
		c.s.h.Clock.Advance(11 * time.Minute)
		for _, kind := range []string{"probe", "nudge"} {
			if o, _ := c.nudge(d, id, map[string]any{"kind": kind}); !o.Accepted {
				t.Fatalf("%s: %+v", kind, o)
			}
		}
		if task := c.task(key); task.Status != domain.StatusClaimed {
			t.Fatalf("two nudges change nothing else: %s", task.Status)
		}
		giveUp(t, c, d, key)
		_, read := c.attemptGet(id)
		if at(read, "state") != "ended" || at(read, "outcome") != "cancelled" || at(read, "ended_by") != "conductor" ||
			at(read, "end_note") != "no response after two nudges" || at(read, "lease_state") != "none" || at(read, "nudge_count") != float64(2) {
			t.Errorf("the attempt after giving up: %v", read)
		}
		if o, _ := c.attempt(c.workerToken, ops.OpAttemptHeartbeat, id, nil); o.Accepted || o.Code != string(domain.CodeAttemptEnded) {
			t.Errorf("the worker's late heartbeat: %+v", o)
		}
	})
}

// giveUp is the dispatcher's task.block with no_response: another actor is refused without force
// (F-1); the dispatcher that claimed the attempt blocks the task and ends its attempt.
func giveUp(t *testing.T, c *consumerOn, d, key string) {
	t.Helper()
	args := map[string]any{"reason": "no response after two nudges", "reason_code": "no_response"}
	if o, _ := c.block(c.dispatcher("other"), key, args); o.Accepted || o.Code != string(domain.CodeTaskHeld) {
		t.Errorf("giving up as another actor without force: %+v", o)
	}
	o, got := c.block(d, key, args)
	if inner, ok := got["task"].(map[string]any); ok { // MCP wraps the task
		got = inner
	}
	if !o.Accepted || at(got, "status") != "blocked" {
		t.Fatalf("giving up: %+v %v", o, got)
	}
	if task := c.task(key); task.Status != domain.StatusBlocked || task.CurrentAttemptID != nil || *task.StatusReason != domain.ReasonNoResponse {
		t.Errorf("the task after giving up: %s %v %v", task.Status, task.CurrentAttemptID, task.StatusReason)
	}
}

// S-13 criterion 2: a heartbeat that moves a lease from late to live sends one beat, with no
// sequence number; no other heartbeat sends anything (06#4.3).
func TestS13_AC2_AHeartbeatFromLateToLiveSendsOneBeat(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("beat", "opus", nil)
		got := c.claimed(opus)
		id, taskID := text(got, "attempt", "id"), text(got, "task", "id")
		sent := func() int { return len(c.s.h.Signals.Batches()) }
		beat := func(args map[string]any) {
			t.Helper()
			if o, _ := c.attempt(c.token, ops.OpAttemptHeartbeat, id, args); !o.Accepted {
				t.Fatalf("heartbeat %v: %+v", args, o)
			}
		}
		c.s.h.Clock.Advance(2 * time.Minute)
		before := sent()
		beat(nil)
		if sent() != before {
			t.Errorf("an ordinary heartbeat sent %d signals", sent()-before)
		}
		c.s.h.Clock.Advance(11 * time.Minute)
		beat(nil)
		checkBeat(t, c.s.h.Signals.Batches(), before, taskID)
		beat(nil)
		if sent() != before+1 {
			t.Errorf("a heartbeat of a live lease sent a signal")
		}
		c.s.h.Clock.Advance(11 * time.Minute)
		beat(map[string]any{"progress_note": "still here"})
		if last := c.s.h.Signals.Batches()[before+1]; len(last) != 1 || last[0].Seq == nil {
			t.Errorf("a heartbeat with a note is an event with its own signal, not a beat: %+v", last)
		}
	})
}

// checkBeat: the batch after the first n holds one signal, the beat of the task: no seq.
func checkBeat(t *testing.T, batches [][]ops.Signal, n int, taskID string) {
	t.Helper()
	if len(batches) != n+1 || len(batches[n]) != 1 {
		t.Fatalf("a heartbeat from late to live: want one batch of one signal, got %v", batches[n:])
	}
	if s := batches[n][0]; s.Seq != nil || s.Action != ops.OpAttemptHeartbeat || s.TaskID == nil || s.TaskID.String() != taskID || s.TaskVersion == nil {
		t.Errorf("the beat: %+v", s)
	}
}
