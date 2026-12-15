package harness_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Holds and usage (C-18 and C-19, both "could"; W4-11) on REST and on MCP, on the same fresh core per
// surface as the queue's. worker-1 is the borrowed worker; the dispatcher holds and releases it.

// hold calls actor.hold or actor.unhold on the worker with handle as token.
func (c *consumerOn) hold(token, op, handle string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	return c.postOn(token, rowOp{op: op, param: "actor", base: "/actors/", id: handle}, args)
}

// holdWorker must be accepted: the worker is held for the reason.
func (c *consumerOn) holdWorker(token, reason string) {
	c.t.Helper()
	o, got := c.hold(token, ops.OpActorHold, "worker-1", map[string]any{"reason": reason})
	if !o.Accepted || text(got, "held_reason") != reason || text(got, "held_at") == "" || text(got, "handle") != "worker-1" {
		c.t.Fatalf("hold worker-1: %+v %v", o, got)
	}
}

// C-18 criterion 1: given a held worker, when a pull or claim is made on its behalf, then it is
// refused with the reason.
func TestC18_AC1_AClaimForAHeldWorkerIsRefusedWithTheReason(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		d, worker := c.dispatcher("conductor"), c.worker()
		c.ready("one", "opus", nil)
		c.ready("two", "opus", nil)
		c.holdWorker(d, "the owner is using this tab")
		if o, _ := c.claim(worker, map[string]any{"lane": "opus"}); o.Accepted || o.Code != string(domain.CodeActorHeld) {
			t.Errorf("the worker's own pull while held: %+v", o)
		}
		if o, _ := c.claim(d, map[string]any{"lane": "opus", "holder": "worker-1"}); o.Accepted || o.Code != string(domain.CodeActorHeld) {
			t.Errorf("the dispatcher's claim for the held worker: %+v", o)
		}
		worker1, err := c.s.h.Store.ActorByHandle(c.ctx, "worker-1")
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.s.h.ClaimTask(c.ctx, domain.Caller{ActorID: worker1.ID, Surface: domain.SurfaceAPI, RequestID: "held"}, ops.QueueClaim{Lane: new("opus")})
		if r, ok := domain.RefusalOf(err); !ok || r.HeldReason != "the owner is using this tab" || !strings.Contains(r.Detail, "the owner is using this tab") {
			t.Errorf("the refusal names the reason: %v", err)
		}
		if o, _ := c.claim(c.another(), map[string]any{"lane": "opus"}); !o.Accepted {
			t.Errorf("another worker is not held: %+v", o)
		}
		holdRefusals(t, c, d, worker)
	})
}

// holdRefusals: a hold needs a reason, a known worker that can be borrowed and dispatch or admin.
func holdRefusals(t *testing.T, c *consumerOn, d, worker string) {
	t.Helper()
	for name, want := range map[string]struct {
		token, handle string
		args          map[string]any
		code          domain.Code
	}{
		"no reason":      {d, "worker-1", map[string]any{}, domain.CodeValidationFailed},
		"the owner":      {d, domain.OwnerHandle, map[string]any{"reason": "no"}, domain.CodeValidationFailed},
		"nobody":         {d, "nobody", map[string]any{"reason": "no"}, domain.CodeNotFound},
		"the worker":     {worker, "worker-1", map[string]any{"reason": "no"}, domain.CodeForbidden},
		"a reader":       {c.token, "worker-1", map[string]any{"reason": "no"}, domain.CodeForbidden},
		"unhold nobody":  {d, "nobody", map[string]any{}, domain.CodeNotFound},
		"unhold, worker": {worker, "worker-1", map[string]any{}, domain.CodeForbidden},
	} {
		op := ops.OpActorHold
		if strings.HasPrefix(name, "unhold") {
			op = ops.OpActorUnhold
		}
		if o, _ := c.hold(want.token, op, want.handle, want.args); o.Accepted || o.Code != string(want.code) {
			t.Errorf("%s: %+v, want %s", name, o, want.code)
		}
	}
}

// C-18 criterion 2: given a held worker with an open attempt, the attempt is not listed as late
// while the hold lasts.
func TestC18_AC2_AHeldWorkersAttemptIsNotLate(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		d, worker := c.dispatcher("conductor"), c.worker()
		c.ready("quiet", "opus", nil)
		id := c.claimAs(worker, map[string]any{"lane": "opus"})
		c.s.h.Clock.Advance(11 * time.Minute)
		leaseState := func() string { _, got := c.attemptGet(id); return text(got, "lease_state") }
		listed := func(state string) int {
			_, page := c.s.ask(t, c.token, call{op: ops.OpAttemptList, method: http.MethodGet, path: "/attempts?lease_state=" + state, args: map[string]any{"lease_state": []string{state}}})
			return len(ids(page))
		}
		if leaseState() != "late" || listed("late") != 1 {
			t.Fatalf("before the hold the attempt is late: %s", leaseState())
		}
		c.holdWorker(d, "borrowed")
		if got := leaseState(); got != "live" || listed("late") != 0 || listed("live") != 1 {
			t.Errorf("held: lease_state %s, %d late, %d live", got, listed("late"), listed("live"))
		}
		if o, _ := c.hold(d, ops.OpActorUnhold, "worker-1", map[string]any{"reason": "done"}); !o.Accepted {
			t.Fatalf("unhold: %+v", o)
		}
		if leaseState() != "late" {
			t.Errorf("after the hold the attempt is late again: %s", leaseState())
		}
	})
}

// C-18 criterion 3: given the hold is released, the worker can claim again, and the hold and the
// release are both audited.
func TestC18_AC3_AReleasedWorkerClaimsAgainAndBothAreAudited(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		d, worker := c.dispatcher("conductor"), c.worker()
		c.ready("one", "opus", nil)
		c.holdWorker(d, "borrowed")
		c.holdWorker(d, "borrowed") // the same hold again changes nothing (E-2)
		if o, _ := c.claim(worker, map[string]any{"lane": "opus"}); o.Code != string(domain.CodeActorHeld) {
			t.Fatalf("held: %+v", o)
		}
		o, got := c.hold(d, ops.OpActorUnhold, "worker-1", map[string]any{"reason": "back to work"})
		if !o.Accepted || at(got, "held_at") != nil || at(got, "held_reason") != nil {
			t.Fatalf("unhold: %+v %v", o, got)
		}
		if o, _ := c.hold(d, ops.OpActorUnhold, "worker-1", nil); !o.Accepted { // not held: nothing to do
			t.Errorf("unhold of a worker not held: %+v", o)
		}
		if o, _ := c.claim(worker, map[string]any{"lane": "opus"}); !o.Accepted {
			t.Errorf("the released worker claims: %+v", o)
		}
		for action, reason := range map[string]string{ops.OpActorHold: "borrowed", ops.OpActorUnhold: "back to work"} {
			page, err := c.s.h.ListEvents(c.ctx, acceptOwner, ops.EventFilter{Action: &action})
			if err != nil || len(page.Events) != 1 || *page.Events[0].Reason != reason || page.Events[0].Entity != domain.EntityActor {
				t.Errorf("%s is one audited event with its reason: %v %+v", action, err, page.Events)
			}
		}
	})
}

// usage calls attempt.record_usage as token.
func (c *consumerOn) usage(token, id string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	return c.attempt(token, ops.OpAttemptRecordUsage, id, args)
}

// finished is an attempt the consumer claimed and finished as done: its id and its task's key.
func (c *consumerOn) finished() (id, key string) {
	c.t.Helper()
	c.ready("costly", "opus", nil)
	got := c.claimed(map[string]any{"lane": "opus"})
	id, key = text(got, "attempt", "id"), text(got, "task", "key")
	if o, _ := c.attempt(c.token, ops.OpAttemptFinish, id, result("done")); !o.Accepted {
		c.t.Fatalf("finish: %+v", o)
	}
	return id, key
}

// C-19 criterion 1: given a result, when I add usage, it is stored on that attempt, and missing
// figures stay empty, not zero.
func TestC19_AC1_UsageIsStoredOnTheAttemptAndMissingFiguresStayEmpty(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		id, _ := c.finished()
		o, got := c.usage(c.token, id, map[string]any{
			"input_tokens": 1200, "output_tokens": 300, "turns": 4, "cost_usd": "0.4120", "usage_detail": map[string]any{"model": "opus"},
		})
		if !o.Accepted {
			t.Fatalf("record usage: %+v %v", o, got)
		}
		_, read := c.attemptGet(id)
		usageHolds(t, at(got, "attempt"))
		usageHolds(t, read)
		if at(read, "summary") == nil || at(read, "outcome") != "done" {
			t.Errorf("the result is still there: %v", read)
		}
		usageActors(t, c, id)
	})
}

// usageHolds: the figures sent are there, the cost as a decimal in text, the ones not sent empty.
func usageHolds(t *testing.T, answer any) {
	t.Helper()
	if at(answer, "input_tokens") != float64(1200) || at(answer, "output_tokens") != float64(300) || at(answer, "turns") != float64(4) ||
		at(answer, "cost_usd") != "0.412" || at(answer, "usage_detail", "model") != "opus" {
		t.Errorf("the usage on the attempt: %v", answer)
	}
	for _, name := range []string{"cache_read_tokens", "cache_write_tokens", "tool_calls", "active_seconds"} {
		if v := at(answer, name); v != nil {
			t.Errorf("%s was never sent and stays empty, got %v", name, v)
		}
	}
}

// usageActors: the attempt's actors and a Producer may record usage; a reader may not.
func usageActors(t *testing.T, c *consumerOn, id string) {
	t.Helper()
	if o, _ := c.usage(c.another(), id, map[string]any{"tool_calls": 9}); !o.Accepted {
		t.Errorf("a Producer records usage on an attempt it does not hold: %+v", o)
	}
	read := []domain.Capability{domain.CapRead}
	reader := harness.Token(t, c.s.h, "reader", read, read)
	if o, _ := c.usage(reader, id, map[string]any{"tool_calls": 9}); o.Accepted || o.Code != string(domain.CodeForbidden) {
		t.Errorf("a reader records usage: %+v", o)
	}
	if o, _ := c.usage(c.token, "00000000-0000-4000-8000-0000000000ff", map[string]any{"tool_calls": 9}); o.Accepted || o.Code != string(domain.CodeNotFound) {
		t.Errorf("usage on no attempt: %+v", o)
	}
}

// C-19 criterion 2: negative or non-numeric figures are refused.
func TestC19_AC2_NegativeOrNonNumericFiguresAreRefused(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		id, _ := c.finished()
		for name, args := range map[string]map[string]any{
			"a negative count":    {"input_tokens": -5},
			"a negative cost":     {"cost_usd": "-0.5"},
			"a fraction":          {"turns": 1.5},
			"a text for a count":  {"turns": "many"},
			"a number for a cost": {"cost_usd": 0.41},
			"a text for a cost":   {"cost_usd": "free"},
			"a list for detail":   {"usage_detail": []any{1}},
			"no figure at all":    {},
			"an unknown figure":   {"dollars": 1},
		} {
			if o, _ := c.usage(c.token, id, args); o.Accepted || o.Code != string(domain.CodeValidationFailed) {
				t.Errorf("%s: %+v", name, o)
			}
		}
		if _, got := c.attemptGet(id); at(got, "input_tokens") != nil || at(got, "turns") != nil || at(got, "cost_usd") != nil {
			t.Errorf("refused figures are not stored: %v", got)
		}
	})
}

// C-19 criterion 3: given an attempt that already has usage, when I send it again with the same
// request key, it is not added twice. The same figures under a new key change nothing either (E-2);
// a different figure replaces the old one, and the event keeps the old.
func TestC19_AC3_UsageSentAgainIsNotAddedTwice(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		id, key := c.finished()
		args := map[string]any{"attempt": id, "input_tokens": 1200, "cost_usd": "0.41"}
		send := call{op: ops.OpAttemptRecordUsage, method: http.MethodPost, path: "/attempts/" + id + "/record_usage", body: jsonBody(map[string]any{"input_tokens": 1200, "cost_usd": "0.41"}), args: args, key: "usage-once"}
		first, a := c.s.ask(t, c.token, send)
		second, b := c.s.ask(t, c.token, send)
		if !first.Accepted || !second.Accepted || at(a, "attempt", "input_tokens") != float64(1200) || at(b, "attempt", "input_tokens") != float64(1200) {
			t.Fatalf("the same call twice: %+v %v, %+v %v", first, a, second, b)
		}
		count := func() int { return usageEvents(c, key) }
		if count() != 1 {
			t.Errorf("one event for the same key twice: %d", count())
		}
		if o, _ := c.usage(c.token, id, map[string]any{"input_tokens": 1200}); !o.Accepted || count() != 1 {
			t.Errorf("the same figures under a new key write nothing: %+v, %d events", o, count())
		}
		if o, got := c.usage(c.token, id, map[string]any{"input_tokens": 5000}); !o.Accepted || at(got, "attempt", "input_tokens") != float64(5000) || at(got, "attempt", "cost_usd") != "0.41" {
			t.Fatalf("a changed figure replaces the old one and leaves the others: %+v %v", o, got)
		}
		e := lastOf(c.events(key), ops.OpAttemptRecordUsage)
		if count() != 2 || e == nil || !changedFrom(e.Changes, "input_tokens", "1200", "5000") {
			t.Errorf("the second event keeps the old figure: %d events, %+v", count(), e)
		}
	})
}

// usageEvents counts the usage events on the task.
func usageEvents(c *consumerOn, key string) int {
	n := 0
	for _, e := range c.events(key) {
		if e.Action == ops.OpAttemptRecordUsage {
			n++
		}
	}
	return n
}

// changedFrom says whether changes record field going from before to after.
func changedFrom(changes []domain.Change, field, before, after string) bool {
	for _, c := range changes {
		if c.Field == field {
			return string(c.Before) == before && string(c.After) == after
		}
	}
	return false
}
