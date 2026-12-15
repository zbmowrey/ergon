package harness_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The server side of the dispatcher stories S-25 and S-26 (W4-19), on REST and on MCP. The
// dispatcher's own half (reconcile, journal, replay order) is proved by crew's tests and the W4-14
// rehearsal in know (projects/ergon/evidence/w4-14); these tests name each criterion here and prove
// what Ergon must answer for it to hold.

// S-25 criterion 1: what a returning dispatcher sends before it pulls is accepted: a heartbeat for
// an attempt it holds, a release (with its reason) for one it has no worker for; the released task
// is then pullable again.
func TestS25_AC1_AReturningDispatcherHeartbeatsAndReleasesBeforeItPulls(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		kept := c.ready("kept", "opus", nil)
		dropped := c.ready("dropped", "opus", nil)
		keptID, _ := at(c.claimed(opus), "attempt", "id").(string)
		droppedID, _ := at(c.claimed(opus), "attempt", "id").(string)
		if o, _ := c.attempt(c.token, ops.OpAttemptHeartbeat, keptID, map[string]any{}); !o.Accepted {
			t.Fatalf("the heartbeat for an attempt it holds: %+v", o)
		}
		if o, _ := c.attempt(c.token, ops.OpAttemptRelease, droppedID, map[string]any{"reason": "crew reconcile: no worker for this attempt"}); !o.Accepted {
			t.Fatalf("the release of an attempt with no worker: %+v", o)
		}
		if got := c.task(kept.Key); got.Status != domain.StatusClaimed {
			t.Errorf("the kept task is %s", got.Status)
		}
		if got := c.task(dropped.Key); got.Status != domain.StatusReady {
			t.Errorf("the released task is %s", got.Status)
		}
		if o, got := c.claim(c.token, opus); !o.Accepted || at(got, "task", "key") != dropped.Key {
			t.Errorf("the pull after reconciling: %+v %v", o, got)
		}
	})
}

// S-25 criterion 2: an attempt that expired while the dispatcher was away and that nobody took
// revives on its heartbeat: the same attempt, claimed again, no failure kept, nothing lost.
func TestS25_AC2_AnExpiredAttemptNobodyTookRevives(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		id, _ := at(c.claimed(opus), "attempt", "id").(string)
		c.s.h.Clock.Advance(2 * ops.IdempotencyRetention)
		if n := c.sweep(); n != 1 {
			t.Fatalf("the sweep ended %d attempts", n)
		}
		if got := c.task(task.Key); got.Status != domain.StatusReady {
			t.Fatalf("after the sweep: %s", got.Status)
		}
		o, beat := c.attempt(c.token, ops.OpAttemptHeartbeat, id, map[string]any{})
		if !o.Accepted || at(beat, "revived") != true || at(beat, "attempt", "outcome") != nil {
			t.Fatalf("the revival: %+v %v", o, beat)
		}
		if got := c.task(task.Key); got.Status != domain.StatusClaimed {
			t.Errorf("after the revival: %s", got.Status)
		}
	})
}

// S-25 criterion 3: an attempt taken by someone else meanwhile answers the first holder's heartbeat
// attempt_ended, naming who holds the task now, so the dispatcher can stop that worker (S-28).
func TestS25_AC3_AnAttemptTakenMeanwhileTellsTheFirstHolder(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("work", "opus", nil)
		id, _ := at(c.claimed(opus), "attempt", "id").(string)
		c.s.h.Clock.Advance(2 * ops.IdempotencyRetention)
		c.sweep()
		if o, got := c.claim(c.another(), opus); !o.Accepted || at(got, "attempt", "number") != 2.0 {
			t.Fatalf("the second claim: %+v %v", o, got)
		}
		o, got := c.attempt(c.token, ops.OpAttemptHeartbeat, id, map[string]any{})
		if o.Code != string(domain.CodeAttemptEnded) || !holds(got, "consumer-2") {
			t.Errorf("the first holder's heartbeat: %+v %v", o, got)
		}
	})
}

// commentWith sends a comment on task under the given idempotency key.
func (c *consumerOn) commentWith(task, key, body string) outcome {
	c.t.Helper()
	args := map[string]any{"body": body}
	o, _ := c.s.ask(c.t, c.token, call{
		op: ops.OpCommentAdd, method: http.MethodPost, path: "/tasks/" + task + "/comments",
		body: jsonBody(args), args: map[string]any{"task": task, "body": body}, key: key,
	})
	return o
}

// commentEvents counts the comment.add events of the task key.
func (c *consumerOn) commentEvents(key string) int {
	n := 0
	for _, e := range c.events(key) {
		if e.Action == ops.OpCommentAdd {
			n++
		}
	}
	return n
}

// commentKeys are the idempotency keys of the task's comment.add events, oldest first.
func (c *consumerOn) commentKeys(key string) []string {
	var keys []string
	for _, e := range c.events(key) {
		if e.Action == ops.OpCommentAdd && e.IdempotencyKey != nil {
			keys = append(keys, *e.IdempotencyKey)
		}
	}
	return keys
}

// S-26 criterion 1: entries replayed for one task, each under its own key, take effect in the order
// sent, one event each.
func TestS26_AC1_ReplayedEntriesTakeEffectInTheOrderSent(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		for i, key := range []string{"journal-1", "journal-2", "journal-3"} {
			if o := c.commentWith(task.Key, key, []string{"first", "second", "third"}[i]); !o.Accepted {
				t.Fatalf("entry %s: %+v", key, o)
			}
		}
		if keys := c.commentKeys(task.Key); !slices.Equal(keys, []string{"journal-1", "journal-2", "journal-3"}) {
			t.Errorf("the comment events' keys in order: %v", keys)
		}
	})
}

// S-26 criterion 2: an entry sent again under its key (its answer was lost) takes effect once.
func TestS26_AC2_AnEntrySentAgainTakesEffectOnce(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		for range 3 {
			if o := c.commentWith(task.Key, "journal-lost", "once"); !o.Accepted {
				t.Fatalf("the send: %+v", o)
			}
		}
		if n := c.commentEvents(task.Key); n != 1 {
			t.Errorf("%d comment events after three sends of one entry", n)
		}
	})
}

// S-26 criterion 3: an entry refused on replay writes nothing and leaves other tasks' entries to go on.
func TestS26_AC3_ARefusedEntryWritesNothingAndOtherTasksGoOn(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		bad := c.ready("bad", "opus", nil)
		good := c.ready("good", "opus", nil)
		if o := c.commentWith(bad.Key, "journal-bad", ""); o.Accepted || o.Code != string(domain.CodeValidationFailed) {
			t.Fatalf("the refused entry: %+v", o)
		}
		if o := c.commentWith(good.Key, "journal-good", "goes on"); !o.Accepted {
			t.Fatalf("another task's entry: %+v", o)
		}
		if c.commentEvents(bad.Key) != 0 || c.commentEvents(good.Key) != 1 {
			t.Errorf("events: bad %d, good %d", c.commentEvents(bad.Key), c.commentEvents(good.Key))
		}
	})
}

// S-26 criterion 4: a claim is never journalled, so it is sent fresh after an outage; the server
// side of that is that each claim is its own: two claims make two attempts on two tasks.
func TestS26_AC4_ClaimsAreNeverReplayedAsOne(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("one", "opus", nil)
		c.ready("two", "opus", nil)
		first, _ := at(c.claimed(opus), "attempt", "id").(string)
		second, _ := at(c.claimed(opus), "attempt", "id").(string)
		if first == "" || second == "" || first == second {
			t.Errorf("two claims gave attempts %q and %q", first, second)
		}
	})
}
