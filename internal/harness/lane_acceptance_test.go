package harness_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Lanes and the queue (C-12, C-17; W4-10) on REST and on MCP, on the same footing as the claim's
// acceptance tests (claim_acceptance_test.go).

// routing makes opus accept work from sonnet (LN-2) and fable a guarded lane (LN-3).
func (c *consumerOn) routing() {
	c.t.Helper()
	for _, l := range []domain.LaneSave{
		{Key: "opus", Name: "opus", AcceptsFrom: []string{"sonnet"}}, {Key: "fable", Name: "fable", Guarded: true},
	} {
		if _, err := c.s.h.SaveLane(c.ctx, acceptOwner, ops.LaneSaveInput{Lane: l}); err != nil {
			c.t.Fatal(err)
		}
	}
}

// moveLane calls task.update with a new lane as token; relayed adds on_behalf_of the owner.
func (c *consumerOn) moveLane(token, task, lane string, relayed bool) outcome {
	c.t.Helper()
	v := c.task(task).Version
	body := fmt.Sprintf(`{"lane":%q,"reason":"move","expected_version":%d}`, lane, v)
	args := map[string]any{"task": task, "lane": lane, "reason": "move", "expected_version": v}
	if relayed {
		body = fmt.Sprintf(`{"lane":%q,"reason":"move","expected_version":%d,"on_behalf_of":"owner"}`, lane, v)
		args["on_behalf_of"] = domain.OwnerHandle
	}
	o, _ := c.s.ask(c.t, token, call{op: ops.OpTaskUpdate, method: http.MethodPatch, path: "/tasks/" + task, body: body, args: args, key: c.key()})
	return o
}

// C-12 criterion 1: a sonnet task claimed for opus records the lane it was filed in and the lane
// it ran in.
func TestC12_AC1_AClaimRecordsBothLanes(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.routing()
		task := c.ready("hard", "sonnet", nil)
		got := c.claimed(map[string]any{"lane": "opus", "include_accepted": true})
		if at(got, "task", "key") != task.Key || at(got, "accepted") != true ||
			at(got, "attempt", "lane") != "opus" || at(got, "attempt", "task_lane") != "sonnet" {
			t.Errorf("a sonnet task claimed for opus: %v", got)
		}
		if peeked := at(c.peek(map[string]any{"lane": "opus"}), "lanes", 0, "open_attempts", 0); at(peeked, "lane") != "opus" || at(peeked, "task_lane") != "sonnet" {
			t.Errorf("the open attempt: %v", peeked)
		}
	})
}

// C-12 criterion 2: moving a task into a guarded lane without the owner's consent is refused
// (LN-3), and the task stays where it was.
func TestC12_AC2_AMoveIntoAGuardedLaneNeedsConsent(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.routing()
		task := c.ready("hard", "sonnet", nil)
		if o := c.moveLane(c.token, task.Key, "fable", false); o.Accepted || o.Code != string(domain.CodeForbidden) {
			t.Errorf("a move into fable with no consent: %+v", o)
		}
		if got := c.task(task.Key); *got.Lane != "sonnet" || got.Version != task.Version {
			t.Errorf("after the refusal: lane %s version %d", *got.Lane, got.Version)
		}
	})
}

// C-12 criterion 3: the owner's move, and one relayed on the owner's behalf, are allowed; the
// relayed event records the consent.
func TestC12_AC3_TheOwnerOrARelayMayMoveIntoAGuardedLane(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.routing()
		viaOwner, viaRelay := c.ready("by owner", "sonnet", nil), c.ready("by relay", "sonnet", nil)
		owner := harness.Token(t, c.s.h, domain.OwnerHandle, domain.AllCapabilities(), domain.AllCapabilities())
		if o := c.moveLane(owner, viaOwner.Key, "fable", false); !o.Accepted {
			t.Errorf("the owner's move: %+v", o)
		}
		caps := []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapRelay}
		relay := harness.Token(t, c.s.h, "relay-agent", caps, caps)
		if o := c.moveLane(relay, viaRelay.Key, "fable", true); !o.Accepted {
			t.Fatalf("the relayed move: %+v", o)
		}
		if got := c.task(viaRelay.Key); *got.Lane != "fable" {
			t.Errorf("the relayed task's lane: %s", *got.Lane)
		}
		history, err := c.s.h.TaskHistory(c.ctx, acceptOwner, viaRelay.Key, ops.Page{Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		last := history.Events[len(history.Events)-1]
		if last.Action != ops.OpTaskUpdate || last.OnBehalfOf == nil || *last.OnBehalfOf != domain.OwnerActorID() {
			t.Errorf("the relayed event: %s on behalf of %v", last.Action, last.OnBehalfOf)
		}
	})
}

// laneRow is one lane's entry in queue.peek's answer.
func laneRow(t *testing.T, got map[string]any, lane string) any {
	t.Helper()
	for i := range 10 {
		if row := at(got, "lanes", i); row != nil && at(row, "lane") == lane {
			return row
		}
	}
	t.Fatalf("no entry for lane %s in %v", lane, got)
	return nil
}

// C-17 criteria 1 and 2: each lane shows its ready, waiting, claimed and needs-owner counts and the
// oldest ready age; an empty lane is listed with zeros and no age.
func TestC17_AC1_C17_AC2_EachLaneShowsItsCounts(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("old", "opus", nil)
		c.s.h.Clock.Advance(90 * time.Second)
		c.ready("newer", "opus", nil)
		dep := c.file("dep", "sonnet", nil)
		c.dependOn(c.ready("waits", "opus", nil), dep)
		asks := c.ready("asks", "opus", nil)
		c.ready("sonnet one", "sonnet", nil)
		if task := c.ready("needs a yes", "opus", domain.Input{"requires_approval": true}); task.Status != domain.StatusNeedsOwner {
			t.Fatalf("a readied task needing approval is %s, want needs_owner (T-03)", task.Status)
		}
		got := c.claimed(map[string]any{"task": asks.Key})
		if at(got, "claimed") != true {
			t.Fatalf("claiming the task that will wait on the owner: %v", got)
		}
		id, _ := at(got, "attempt", "id").(string)
		if o, _ := c.attempt(c.token, ops.OpAttemptStart, id, map[string]any{}); !o.Accepted {
			t.Fatalf("start: %+v", o)
		}
		c.s.h.Clock.Advance(30 * time.Second)
		all := c.peek(map[string]any{})
		wantCounts(t, at(laneRow(t, all, "opus"), "counts"), []any{2.0, 1.0, 1.0, 1.0, 120.0})
		wantCounts(t, at(laneRow(t, all, "haiku"), "counts"), []any{0.0, 0.0, 0.0, 0.0, nil})
	})
}

// wantCounts checks one lane's counts: ready, waiting, claimed, needs owner and the oldest age (nil for none).
func wantCounts(t *testing.T, counts any, want []any) {
	t.Helper()
	m, _ := counts.(map[string]any)
	for i, k := range []string{"ready", "waiting", "claimed", "needs_owner", "oldest_ready_age_seconds"} {
		if got, ok := m[k]; !ok || got != want[i] {
			t.Errorf("counts %v, want %v", counts, want)
			return
		}
	}
}

// C-17 criterion 3: with 1,000 open tasks the answer for every lane comes back in 200 ms. The 200 ms
// is asserted on PostgreSQL (postgres/peek_time_test.go); the in-memory store here is a test double
// that scans every task for each one's children, so this run logs its time and only guards against
// the answer growing without bound (the race detector and a loaded runner made it 1.5 s).
func TestC17_AC3_ThousandTasksPeekUnder200ms(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		lanes := []string{"opus", "sonnet", "haiku", "fable"}
		for i := range 1000 {
			c.ready(fmt.Sprintf("task %d", i), lanes[i%len(lanes)], nil)
		}
		start := time.Now() // ast-grep-ignore: pl2-clock-port -- a wall-clock measure of the answer's speed, not core time
		got := c.peek(map[string]any{})
		took := time.Since(start) // ast-grep-ignore: pl2-clock-port -- the same measure
		t.Logf("C17_AC3: peek over 1000 tasks on %s took %s", c.s.name, took)
		if took > 5*time.Second {
			t.Errorf("the peek took %s", took)
		}
		if at(laneRow(t, got, "opus"), "counts", "ready") != 250.0 {
			t.Errorf("opus ready: %v", at(laneRow(t, got, "opus"), "counts"))
		}
	})
}

// C-17 criterion 4: a lane's next tasks come in pull order with their priority.
func TestC17_AC4_TheNextTasksComeInPullOrderWithPriority(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("first normal", "opus", nil)
		c.ready("urgent", "opus", domain.Input{"priority": "urgent"})
		c.ready("high", "opus", domain.Input{"priority": "high"})
		row := laneRow(t, c.peek(map[string]any{"lane": "opus"}), "opus")
		var got []any
		for i := range 3 {
			got = append(got, at(row, "next", i, "priority"))
		}
		if fmt.Sprint(got) != "[urgent high normal]" || at(row, "next", 0, "title") != "urgent" {
			t.Errorf("the head in pull order: %v", got)
		}
	})
}

// C-17 criterion 5: a lane that does not exist is refused naming the lane, and no other lane's
// counts come back in its place.
func TestC17_AC5_AnUnknownLaneIsRefusedNotSubstituted(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		o, got := c.s.ask(t, c.token, call{op: ops.OpQueuePeek, method: http.MethodGet, path: "/queue/peek?lane=gpt", args: map[string]any{"lane": "gpt"}})
		if o.Accepted || o.Code != string(domain.CodeValidationFailed) || !holds(got, "lane") || holds(got, "counts") || at(got, "lanes") != nil {
			t.Errorf("an unknown lane: %+v %v", o, got)
		}
	})
}
