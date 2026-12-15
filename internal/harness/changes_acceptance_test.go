package harness_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// The acceptance criteria of changes under a worker (C-14, S-28, P-18 criterion 4; W4-08) on REST
// and on MCP: a forced move ends the holder's attempt, the holder's next call is refused
// attempt_ended, refused calls are counted, and attempt answers carry notices (CL-6, CL-9).

// ownerToken is a token of the owner, the Producer who takes a task back.
func (c *consumerOn) ownerToken() string {
	return harness.Token(c.t, c.s.h, domain.OwnerHandle, nil, domain.AllCapabilities())
}

// move calls a task move (task.block, task.drop, ...) on key as token: POST /tasks/{key}/{verb}.
func (c *consumerOn) move(token, op, key string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	tool := map[string]any{"task": key}
	maps.Copy(tool, args)
	path := "/tasks/" + key + "/" + op[strings.LastIndex(op, ".")+1:]
	return c.s.ask(c.t, token, call{op: op, method: http.MethodPost, path: path, body: jsonBody(args), args: tool, key: c.key()})
}

// list is v as a list, or none.
func list(v any) []any {
	l, _ := v.([]any)
	return l
}

// stored is the attempt as the store holds it.
func (c *consumerOn) stored(id string) domain.Attempt {
	c.t.Helper()
	a, err := c.s.h.Store.Attempt(context.Background(), uuid.MustParse(id))
	if err != nil {
		c.t.Fatal(err)
	}
	return a
}

// held is a ready task claimed and started by worker: the task and the attempt.
func (c *consumerOn) held(worker, title string) (domain.Task, string) {
	c.t.Helper()
	task := c.ready(title, "opus", nil)
	id := c.claimAs(worker, opus)
	if o, got := c.attempt(worker, ops.OpAttemptStart, id, map[string]any{}); !o.Accepted {
		c.t.Fatalf("start: %+v %v", o, got)
	}
	return task, id
}

// takeBacks are the forced moves of S-28 criterion 1 with the status each leaves the task in.
var takeBacks = []struct {
	op     string
	args   map[string]any
	status domain.Status
}{
	{ops.OpTaskBlock, map[string]any{"reason": "the owner stopped it", "force": true}, domain.StatusBlocked},
	{ops.OpTaskDrop, map[string]any{"resolution": "wont_do", "reason": "the owner stopped it", "force": true}, domain.StatusDropped},
	{ops.OpTaskClose, map[string]any{"reason": "the owner stopped it", "force": true}, domain.StatusDone},
	{ops.OpTaskUnready, map[string]any{"reason": "the owner stopped it", "force": true}, domain.StatusInbox},
}

// told says the answer is attempt_ended naming who ended the attempt and why.
func told(o outcome, got map[string]any) bool {
	return o.Code == string(domain.CodeAttemptEnded) && holds(got, domain.OwnerHandle, "the owner stopped it", string(domain.OutcomeCancelled))
}

// C-14 criterion 1: a change with a version read before the owner's edit is refused with the current
// version and the fields that changed.
func TestC14_AC1_AStaleChangeIsRefusedWithWhatChanged(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		read := c.task(task.Key).Version
		if _, err := c.s.h.UpdateTask(c.ctx, acceptOwner, ops.TaskUpdate{Task: task.Key, Fields: domain.Input{"title": "the owner's title"}, ExpectedVersion: &read}); err != nil {
			t.Fatal(err)
		}
		args := map[string]any{"scope": "only the parser", "expected_version": read}
		tool := map[string]any{"task": task.Key}
		maps.Copy(tool, args)
		o, got := c.s.ask(t, c.another(), call{op: ops.OpTaskUpdate, method: http.MethodPatch, path: "/tasks/" + task.Key, body: jsonBody(args), args: tool, key: c.key()})
		if o.Code != string(domain.CodeVersionConflict) || !holds(got, "title") || c.task(task.Key).Scope != nil {
			t.Errorf("a stale change: %+v %v", o, got)
		}
	})
}

// C-14 criterion 2: the owner blocks with force, closes or drops a task the worker holds; the
// worker's next heartbeat, with a note or without, tells it to stop, and its claim has ended.
func TestC14_AC2_AWorkerIsToldToStop(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		owner, worker := c.ownerToken(), c.worker()
		for _, tb := range takeBacks[:3] {
			task, id := c.held(worker, "work "+tb.op)
			if o, got := c.move(owner, tb.op, task.Key, tb.args); !o.Accepted {
				t.Fatalf("%s: %+v %v", tb.op, o, got)
			}
			o, got := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{})
			noted, gotNoted := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{"progress_note": "still going"})
			if !told(o, got) || !told(noted, gotNoted) {
				t.Errorf("%s then a heartbeat: %+v %v; with a note: %+v %v", tb.op, o, got, noted, gotNoted)
			}
			if a := c.stored(id); a.Open() || a.Outcome == nil || *a.Outcome != domain.OutcomeCancelled || c.task(task.Key).CurrentAttemptID != nil {
				t.Errorf("%s: the claim did not end: %+v", tb.op, a)
			}
		}
	})
}

// C-14 criterion 3: a change with the current version succeeds and the version goes up by one.
func TestC14_AC3_AChangeWithTheCurrentVersionSucceeds(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		read := c.task(task.Key).Version
		args := map[string]any{"scope": "only the parser", "expected_version": read}
		tool := map[string]any{"task": task.Key}
		maps.Copy(tool, args)
		o, got := c.s.ask(t, c.another(), call{op: ops.OpTaskUpdate, method: http.MethodPatch, path: "/tasks/" + task.Key, body: jsonBody(args), args: tool, key: c.key()})
		if after := c.task(task.Key); !o.Accepted || after.Version != read+1 || after.Scope == nil {
			t.Errorf("a current change: %+v %v", o, got)
		}
	})
}

// C-14 criterion 4: the holder's own calls need no version, though the owner changed the task, and
// their answers carry notices of what others did, each told once; the holder's own events are not.
func TestC14_AC4_O15_AC4_AttemptCallsCarryNotices(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		worker := c.worker()
		task, id := c.held(worker, "work")
		if o, beat := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{"progress_note": "mine"}); !o.Accepted || len(list(at(beat, "notices"))) != 0 {
			t.Errorf("nothing changed yet: %+v %v", o, beat)
		}
		v := c.task(task.Key).Version
		update := ops.TaskUpdate{Task: task.Key, Fields: domain.Input{"title": "the owner's title"}, ExpectedVersion: &v, Reason: new("a clearer title")}
		if _, err := c.s.h.UpdateTask(c.ctx, acceptOwner, update); err != nil {
			t.Fatal(err)
		}
		if o, got := c.comment(c.ownerToken(), task.Key, map[string]any{"kind": "decision", "body": "use the new parser"}); !o.Accepted {
			t.Fatalf("the owner's comment: %+v %v", o, got)
		}
		o, beat := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{})
		notices := list(at(beat, "notices"))
		if !o.Accepted || len(notices) != 2 || at(notices, 0, "action") != ops.OpTaskUpdate || !slices.Contains(list(at(notices, 0, "fields")), any("title")) ||
			at(notices, 1, "action") != ops.OpCommentAdd || at(notices, 0, "actor") == "" || !holds(at(notices, 0, "summary"), "a clearer title") {
			t.Errorf("the notices: %+v %v", o, notices)
		}
		if _, again := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{}); len(list(at(again, "notices"))) != 0 {
			t.Errorf("told twice: %v", again)
		}
	})
}

// S-28 criterion 1: each forced stop (block, drop, close, unready, release by another) reaches the
// holder on its next call, whichever attempt call it is: attempt_ended with who and why.
func TestS28_AC1_AForcedStopReachesTheHolder(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		owner, worker := c.ownerToken(), c.worker()
		calls := []struct {
			op   string
			args map[string]any
		}{{ops.OpAttemptHeartbeat, map[string]any{}}, {ops.OpAttemptFinish, result("done")}, {ops.OpAttemptStart, map[string]any{}}}
		for i, tb := range takeBacks {
			task, id := c.held(worker, "work "+tb.op)
			if o, got := c.move(owner, tb.op, task.Key, tb.args); !o.Accepted || c.task(task.Key).Status != tb.status {
				t.Fatalf("%s: %+v %v", tb.op, o, got)
			}
			next := calls[i%len(calls)]
			if o, got := c.attempt(worker, next.op, id, next.args); !told(o, got) {
				t.Errorf("%s then %s: %+v %v", tb.op, next.op, o, got)
			}
		}
		_, id := c.held(worker, "work released")
		if o, got := c.attempt(owner, ops.OpAttemptRelease, id, map[string]any{"reason": "the owner stopped it", "force": true}); !o.Accepted {
			t.Fatalf("release by another: %+v %v", o, got)
		}
		if o, got := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{}); !told(o, got) {
			t.Errorf("release by another then a heartbeat: %+v %v", o, got)
		}
	})
}

// S-28 criterion 2: a holder that carries on is refused each time; every refusal is counted on the
// attempt and the first is an attempt.stale_call event.
func TestS28_AC2_RefusedCallsAreCountedAndTheFirstRecorded(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		worker := c.worker()
		task, id := c.held(worker, "work")
		owner := c.ownerToken()
		if o, got := c.move(owner, ops.OpTaskBlock, task.Key, takeBacks[0].args); !o.Accepted {
			t.Fatalf("block: %+v %v", o, got)
		}
		if o, got := c.attempt(owner, ops.OpAttemptRelease, id, map[string]any{"reason": "again", "force": true}); o.Code != string(domain.CodeAttemptEnded) {
			t.Errorf("the owner on the ended attempt: %+v %v", o, got) // refused, and not the holder's stale call
		}
		for range 3 {
			if o, got := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{}); !told(o, got) {
				t.Errorf("a stale heartbeat: %+v %v", o, got)
			}
		}
		stale := slices.DeleteFunc(c.events(task.Key), func(e domain.Event) bool { return e.Action != ops.OpAttemptStaleCall })
		if a := c.stored(id); a.StaleCallCount != 3 || a.StaleCallAt == nil || len(stale) != 1 || stale[0].AttemptID == nil || stale[0].AttemptID.String() != id {
			t.Errorf("the stale calls: count %d at %v; events %+v", a.StaleCallCount, a.StaleCallAt, stale)
		}
	})
}

// P-18 criterion 4: closing a task a Consumer holds is refused task_held unless the Producer sends
// force; with force it is dropped and the holder is told on its next call.
func TestP18_AC4_ClosingAHeldTaskNeedsForce(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		worker := c.worker()
		task, id := c.held(worker, "work")
		producer := c.another()
		drop := map[string]any{"resolution": "obsolete", "reason": "the owner stopped it"}
		if o, got := c.move(producer, ops.OpTaskDrop, task.Key, drop); o.Code != string(domain.CodeTaskHeld) || c.task(task.Key).Status != domain.StatusInProgress {
			t.Errorf("a drop without force: %+v %v", o, got)
		}
		drop["force"] = true
		if o, got := c.move(producer, ops.OpTaskDrop, task.Key, drop); !o.Accepted || c.task(task.Key).Status != domain.StatusDropped {
			t.Fatalf("a drop with force: %+v %v", o, got)
		}
		if o, got := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{}); o.Code != string(domain.CodeAttemptEnded) || !holds(got, "consumer-2", "the owner stopped it") {
			t.Errorf("the holder after the drop: %+v %v", o, got)
		}
	})
}
