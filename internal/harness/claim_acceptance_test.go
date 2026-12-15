package harness_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// The queue's acceptance criteria (C-01 to C-05, S-11; W4-01) on REST and on MCP: each test runs
// on a fresh core per surface, with the environment token's agent (agent-0) as the consumer, the
// owner filing the work through the core and the test clock moved for leases (TS-12).

var acceptOwner = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: "acceptance"}

// consumerOn is one surface as a consumer calls it.
type consumerOn struct {
	t     *testing.T
	s     surface
	token string
	ctx   context.Context
	keys  atomic.Int64
	// workerToken is the token of worker-1 once claimedFor made it (stuck_acceptance_test.go).
	workerToken string
}

// key is a fresh idempotency key for the next write (an agent's write needs one).
func (c *consumerOn) key() string {
	return fmt.Sprintf("acceptance-%d", c.keys.Add(1))
}

// onBoth runs test on REST and on MCP, each with lanes opus, sonnet, fable and haiku.
func onBoth(t *testing.T, test func(t *testing.T, c *consumerOn)) {
	t.Helper()
	for _, mk := range []func(*testing.T) surface{restSurface, mcpSurface} {
		s := mk(t)
		t.Run(string(s.name), func(t *testing.T) {
			c := &consumerOn{t: t, s: s, token: cfg.Token, ctx: context.Background()}
			for _, l := range []string{"opus", "sonnet", "fable", "haiku"} {
				if _, err := s.h.SaveLane(c.ctx, acceptOwner, ops.LaneSaveInput{Lane: domain.LaneSave{Key: l, Name: l}}); err != nil {
					t.Fatal(err)
				}
			}
			test(t, c)
		})
	}
}

// file makes a task in lane with fields more; ready readies it too.
func (c *consumerOn) file(title, lane string, more domain.Input) domain.Task {
	c.t.Helper()
	in := domain.Input{"title": title, "goal": "g", "lane": lane}
	maps.Copy(in, more)
	task, err := c.s.h.CreateTask(c.ctx, acceptOwner, ops.TaskInput{Fields: in})
	if err != nil {
		c.t.Fatal(err)
	}
	return task
}

func (c *consumerOn) ready(title, lane string, more domain.Input) domain.Task {
	c.t.Helper()
	task, err := c.s.h.ReadyTask(c.ctx, acceptOwner, ops.TaskReady{Task: c.file(title, lane, more).Key})
	if err != nil {
		c.t.Fatal(err)
	}
	return task
}

func (c *consumerOn) task(key string) domain.Task {
	c.t.Helper()
	task, err := c.s.h.GetTask(c.ctx, acceptOwner, key)
	if err != nil {
		c.t.Fatal(err)
	}
	return task
}

// another is a second consumer's token.
func (c *consumerOn) another() string {
	caps := []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapConsume}
	return harness.Token(c.t, c.s.h, "consumer-2", caps, caps)
}

func jsonBody(args map[string]any) string {
	b, _ := json.Marshal(args) //nolint:errchkjson // plain test values
	return string(b)
}

// claim calls queue.claim as token.
func (c *consumerOn) claim(token string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	return c.s.ask(c.t, token, call{op: ops.OpQueueClaim, method: http.MethodPost, path: "/queue/claim", body: jsonBody(args), args: args, key: c.key()})
}

// claimed is a claim as the consumer that must be accepted.
func (c *consumerOn) claimed(args map[string]any) map[string]any {
	c.t.Helper()
	o, got := c.claim(c.token, args)
	if !o.Accepted {
		c.t.Fatalf("claim %v: %+v", args, o)
	}
	return got
}

func (c *consumerOn) peek(args map[string]any) map[string]any {
	c.t.Helper()
	q := url.Values{}
	for k, v := range args {
		q.Set(k, fmt.Sprint(v))
	}
	o, got := c.s.ask(c.t, c.token, call{op: ops.OpQueuePeek, method: http.MethodGet, path: "/queue/peek?" + q.Encode(), args: args})
	if !o.Accepted {
		c.t.Fatalf("peek %v: %+v", args, o)
	}
	return got
}

// attempt calls an attempt operation on the attempt id as token.
func (c *consumerOn) attempt(token, op, id string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	return c.postOn(token, rowOp{op: op, param: "attempt", base: "/attempts/", id: id}, args)
}

// rowOp is an operation on one row: the row's id, named param on MCP and at base+id+"/"+verb on REST.
type rowOp struct{ op, param, base, id string }

// postOn posts the operation on the row.
func (c *consumerOn) postOn(token string, r rowOp, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	verb := r.op[strings.LastIndex(r.op, ".")+1:]
	tool := map[string]any{r.param: r.id}
	maps.Copy(tool, args)
	return c.s.ask(c.t, token, call{op: r.op, method: http.MethodPost, path: r.base + r.id + "/" + verb, body: jsonBody(args), args: tool, key: c.key()})
}

// sweep runs lease.sweep as the tick does, long after a start.
func (c *consumerOn) sweep() int {
	c.t.Helper()
	n, err := c.s.h.SweepLeases(c.ctx, harness.Epoch.Add(-time.Hour))
	if err != nil {
		c.t.Fatal(err)
	}
	return n
}

// at is the value at path in an answer: a member of an object, or an index of a list.
func at(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				return nil
			}
			v = l[k]
		}
	}
	return v
}

func atTime(t *testing.T, v any, path ...any) time.Time {
	t.Helper()
	s, _ := at(v, path...).(string)
	got, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("%v at %v: %v", at(v, path...), path, err)
	}
	return got
}

func holds(v any, words ...string) bool {
	b, _ := json.Marshal(v) //nolint:errchkjson // an answer decoded from JSON
	for _, w := range words {
		if !strings.Contains(string(b), w) {
			return false
		}
	}
	return true
}

var opus = map[string]any{"lane": "opus"}

// C-01 criteria 1, 3 and 4: a pull takes the lane's first task by priority then ordinal and claims
// it for the caller; nothing ready is an answer, not an error; a task of any goes to every lane.
func TestC01_AC1_C01_AC3_C01_AC4_APullTakesTheLanesFirstTask(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("fable", "fable", nil)
		c.ready("sonnet", "sonnet", nil)
		normal := c.ready("opus normal", "opus", nil)
		urgent := c.ready("opus urgent", "opus", domain.Input{"priority": "urgent"})
		got := c.claimed(opus)
		if at(got, "task", "key") != urgent.Key || at(got, "attempt", "holder") != "agent-0" || c.task(urgent.Key).Status != domain.StatusClaimed {
			t.Errorf("the first pull: %v", got)
		}
		if got = c.claimed(opus); at(got, "task", "key") != normal.Key {
			t.Errorf("the second pull: %v", got)
		}
		if got = c.claimed(opus); at(got, "claimed") != false {
			t.Errorf("nothing ready: %v", got)
		}
		anyTask := c.ready("any", "any", nil)
		if got = c.claimed(map[string]any{"lane": "haiku"}); at(got, "task", "key") != anyTask.Key {
			t.Errorf("a task of any: %v", got)
		}
	})
}

// C-01 criterion 2: two consumers pulling the one ready task at the same moment: one gets it, the
// other gets none ready.
func TestC01_AC2_TwoConsumersAtOnceNeverShareATask(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("only", "opus", nil)
		tokens := []string{c.token, c.another()}
		for _, tok := range tokens { // each surface session first, outside the race
			c.s.ask(t, tok, call{op: ops.OpQueuePeek, method: http.MethodGet, path: "/queue/peek", args: map[string]any{}})
		}
		answers := make([]map[string]any, len(tokens))
		var wg sync.WaitGroup
		for i, tok := range tokens {
			wg.Go(func() { _, answers[i] = c.claim(tok, opus) })
		}
		wg.Wait()
		if a, b := at(answers[0], "claimed"), at(answers[1], "claimed"); a == b || a == nil || b == nil {
			t.Errorf("two pulls at once: %v and %v", answers[0], answers[1])
		}
	})
}

// C-01 criterion 5: a lane that does not exist is refused naming the lanes there are.
func TestC01_AC5_AnUnknownLaneIsRefusedWithTheValidLanes(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		o, got := c.claim(c.token, map[string]any{"lane": "gpt"})
		if o.Accepted || o.Code != string(domain.CodeValidationFailed) || !holds(got, "opus", "sonnet", "haiku") {
			t.Errorf("an unknown lane: %+v %v", o, got)
		}
	})
}

// dependOn makes from depend on to.
func (c *consumerOn) dependOn(from, to domain.Task) {
	c.t.Helper()
	if _, err := c.s.h.AddLink(c.ctx, acceptOwner, ops.LinkAdd{Link: domain.LinkInput{From: from.Key, To: to.Key, Kind: "depends_on"}}); err != nil {
		c.t.Fatal(err)
	}
}

// C-02 criteria 1 and 2: a task whose dependency is not done is not handed out; once the
// dependency is done, it is, with no other step.
func TestC02_AC1_C02_AC2_ATaskWaitsForItsDependencyToBeDone(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		a, b := c.file("A", "sonnet", nil), c.ready("B", "opus", nil)
		c.dependOn(b, a)
		if got := c.claimed(opus); at(got, "claimed") != false {
			t.Errorf("B with A open: %v", got)
		}
		if _, err := c.s.h.CloseTask(c.ctx, acceptOwner, ops.TaskClose{Task: a.Key, Reason: new("done")}); err != nil {
			t.Fatal(err)
		}
		if got := c.claimed(opus); at(got, "task", "key") != b.Key {
			t.Errorf("B with A done: %v", got)
		}
	})
}

// C-02 criteria 3, 4 and 5: a task whose dependency was dropped is not handed out and the answer
// says so; a task not yet due waits for its time; a pull that finds only waiting tasks says how
// many wait and on what.
func TestC02_AC3_C02_AC4_C02_AC5_WaitingTasksSayWhatTheyWaitOn(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		a, b := c.file("A", "sonnet", nil), c.ready("B", "opus", nil)
		c.dependOn(b, a)
		if _, err := c.s.h.DropTask(c.ctx, acceptOwner, ops.TaskDrop{Task: a.Key, Drop: domain.DropInput{Resolution: domain.ResolutionWontDo}, Reason: new("no")}); err != nil {
			t.Fatal(err)
		}
		later := c.ready("later", "opus", domain.Input{"not_before": c.s.h.Clock.Now().Add(time.Hour)})
		got := c.claimed(opus)
		if at(got, "claimed") != false || at(got, "waiting", domain.NotEligibleDependencyDropped) != 1.0 || at(got, "waiting", domain.NotEligibleNotBefore) != 1.0 {
			t.Errorf("only waiting tasks: %v", got)
		}
		c.s.h.Clock.Advance(time.Hour + time.Second)
		if got = c.claimed(opus); at(got, "task", "key") != later.Key {
			t.Errorf("once its time came: %v", got)
		}
	})
}

// C-03: a claim by id takes a ready task as a pull would; a task someone holds is refused naming
// the holder and the lease expiry; a task that is not ready is refused with why.
func TestC03_AC1_C03_AC2_C03_AC3_AClaimByID(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		first, second := c.ready("first", "opus", domain.Input{"priority": "urgent"}), c.ready("second", "opus", nil)
		if got := c.claimed(map[string]any{"task": second.Key}); at(got, "task", "key") != second.Key || c.task(second.Key).Status != domain.StatusClaimed {
			t.Errorf("by id: %v", got)
		}
		held := c.task(second.Key)
		o, got := c.claim(c.another(), map[string]any{"task": second.Key})
		if o.Code != string(domain.CodeTaskHeld) || !holds(got, "agent-0", "lease_expires_at") || c.task(second.Key).Version != held.Version {
			t.Errorf("a held task: %+v %v", o, got)
		}
		if _, err := c.s.h.BlockTask(c.ctx, acceptOwner, ops.TaskBlock{Task: first.Key, Reason: new("wait")}); err != nil {
			t.Fatal(err)
		}
		if o, got = c.claim(c.token, map[string]any{"task": first.Key}); o.Code != string(domain.CodeNotEligible) || !holds(got, domain.NotEligibleStatus) {
			t.Errorf("a blocked task: %+v %v", o, got)
		}
	})
}

// C-04 criteria 1, 2 and 5: the claim shows the holder, its worker label and session, when it was
// claimed and the lease; the defaults are 30 minutes and a heartbeat every 5; a heartbeat moves
// the expiry and is recorded, and queue.peek's open attempts show it all.
func TestC04_AC1_C04_AC2_C04_AC5_ALeaseAndItsHeartbeat(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("work", "opus", nil)
		got := c.claimed(map[string]any{"lane": "opus", "worker_label": "alpha", "session_ref": "s-1"})
		now := c.s.h.Clock.Now()
		if at(got, "lease", "heartbeat_seconds") != 300.0 || !atTime(t, got, "lease", "expires_at").Equal(now.Add(30*time.Minute)) {
			t.Errorf("the default lease: %v", at(got, "lease"))
		}
		id, _ := at(got, "attempt", "id").(string)
		c.s.h.Clock.Advance(10 * time.Minute)
		o, beat := c.attempt(c.token, ops.OpAttemptHeartbeat, id, map[string]any{})
		if now = c.s.h.Clock.Now(); !o.Accepted || !atTime(t, beat, "lease", "expires_at").Equal(now.Add(30*time.Minute)) {
			t.Errorf("a heartbeat: %+v %v", o, beat)
		}
		open := at(c.peek(opus), "lanes", 0, "open_attempts", 0)
		if at(open, "holder") != "agent-0" || at(open, "worker_label") != "alpha" || at(open, "session_ref") != "s-1" ||
			!atTime(t, open, "last_heartbeat_at").Equal(now) || !atTime(t, open, "lease_expires_at").Equal(now.Add(30*time.Minute)) ||
			atTime(t, open, "claimed_at").IsZero() {
			t.Errorf("the open attempt: %v", open)
		}
	})
}

// C-04 criteria 3 and 4, S-11 criterion 1: with no heartbeat the lease shows expired; the sweep
// ends the attempt once however often it runs and the task is ready, claimed again with the next
// attempt number; the first holder's heartbeat is then refused.
func TestC04_AC3_C04_AC4_S11_AC1_AnExpiredLeaseFreesTheTaskOnce(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		id, _ := at(c.claimed(opus), "attempt", "id").(string)
		c.s.h.Clock.Advance(30 * time.Minute)
		if state := at(c.peek(opus), "lanes", 0, "open_attempts", 0, "lease_state"); state != string(domain.LeaseExpired) {
			t.Errorf("the lease after 30 minutes: %v", state)
		}
		if n, again := c.sweep(), c.sweep(); n != 1 || again != 0 {
			t.Fatalf("sweeps ended %d then %d", n, again)
		}
		if got := c.task(task.Key); got.Status != domain.StatusReady || *got.StatusReason != domain.ReasonLeaseExpired {
			t.Errorf("after the sweep: %s", got.Status)
		}
		if o, got := c.claim(c.another(), opus); !o.Accepted || at(got, "attempt", "number") != 2.0 {
			t.Fatalf("claimed again: %+v %v", o, got)
		}
		if o, _ := c.attempt(c.token, ops.OpAttemptHeartbeat, id, map[string]any{}); o.Code != string(domain.CodeAttemptEnded) {
			t.Errorf("the first holder's heartbeat: %+v", o)
		}
	})
}

// C-05: a release with a reason makes the task ready in its old place, the reason in its history;
// a release with no reason, or by someone who does not hold the task, is refused and changes nothing.
func TestC05_AC1_C05_AC2_C05_AC3_AReleaseGivesTheTaskBack(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		id, _ := at(c.claimed(opus), "attempt", "id").(string)
		held := c.task(task.Key)
		if o, _ := c.attempt(c.another(), ops.OpAttemptRelease, id, map[string]any{"reason": "mine"}); o.Accepted || c.task(task.Key).Version != held.Version {
			t.Errorf("a release by another: %+v", o)
		}
		if o, _ := c.attempt(c.token, ops.OpAttemptRelease, id, map[string]any{}); o.Code != string(domain.CodeValidationFailed) {
			t.Errorf("a release with no reason: %+v", o)
		}
		if o, _ := c.attempt(c.token, ops.OpAttemptRelease, id, map[string]any{"reason": "no free worker"}); !o.Accepted {
			t.Fatalf("the release: %+v", o)
		}
		got := c.task(task.Key)
		history, err := c.s.h.TaskHistory(c.ctx, acceptOwner, task.Key, ops.Page{Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		last := history.Events[len(history.Events)-1]
		if got.Status != domain.StatusReady || got.Ordinal != task.Ordinal || last.Action != ops.OpAttemptRelease || *last.Reason != "no free worker" {
			t.Errorf("after the release: %s %q; last event %s", got.Status, got.Ordinal, last.Action)
		}
	})
}

// S-11 criterion 2: three expired attempts block the task.
func TestS11_AC2_ThreeExpiredAttemptsBlockTheTask(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		for range 3 {
			c.claimed(opus)
			c.s.h.Clock.Advance(31 * time.Minute)
			c.sweep()
		}
		if got := c.task(task.Key); got.Status != domain.StatusBlocked || *got.StatusReason != domain.ReasonAttemptsExhausted {
			t.Errorf("after three expired attempts: %s", got.Status)
		}
	})
}

// S-11 criteria 3 and 4: for one heartbeat interval after a start the sweep ends nothing; an
// expired attempt nobody took revives on its holder's heartbeat, with no failure kept.
func TestS11_AC3_S11_AC4_TheSweepsGraceAndRevival(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		id, _ := at(c.claimed(opus), "attempt", "id").(string)
		c.s.h.Clock.Advance(time.Hour)
		now := c.s.h.Clock.Now()
		for started, want := range map[time.Time]int{now.Add(-4 * time.Minute): 0, now.Add(-6 * time.Minute): 1} {
			if n, err := c.s.h.SweepLeases(c.ctx, started); err != nil || n != want {
				t.Fatalf("a sweep %s after a start ended %d (%v), want %d", now.Sub(started), n, err, want)
			}
		}
		o, got := c.attempt(c.token, ops.OpAttemptHeartbeat, id, map[string]any{})
		if !o.Accepted || at(got, "revived") != true || at(got, "attempt", "outcome") != nil || c.task(task.Key).Status != domain.StatusClaimed {
			t.Errorf("the revival: %+v %v", o, got)
		}
	})
}
