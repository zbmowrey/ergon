package ops_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// queueRig is a core with lanes opus (accepting sonnet) and sonnet, and two consumers.
type queueRig struct {
	h        harness.Core
	one, two domain.Caller
	ctx      context.Context
	started  time.Time
	t        *testing.T
}

func newQueueRig(t *testing.T, change ...func(*ops.Ports)) *queueRig {
	t.Helper()
	r := &queueRig{
		h: harness.NewCore(t, change...), ctx: context.Background(), t: t,
		one: domain.Caller{ActorID: harness.Agent(1).ID, Surface: domain.SurfaceAPI, RequestID: "r"},
		two: domain.Caller{ActorID: harness.Agent(2).ID, Surface: domain.SurfaceMCP, RequestID: "r"},
	}
	r.started = r.h.Clock.Now()
	for _, l := range []domain.LaneSave{{Key: "sonnet", Name: "Sonnet"}, {Key: "opus", Name: "Opus", AcceptsFrom: []string{"sonnet"}}} {
		if _, err := r.h.SaveLane(r.ctx, ownerOnUI, ops.LaneSaveInput{Lane: l}); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// ready files a ready task in lane with priority p.
func (r *queueRig) ready(title, lane string, p domain.Priority) domain.Task {
	r.t.Helper()
	tk, err := r.h.CreateTask(r.ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": title, "goal": "g", "lane": lane, "priority": string(p)}})
	if err == nil {
		tk, err = r.h.ReadyTask(r.ctx, ownerOnUI, ops.TaskReady{Task: tk.Key})
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return tk
}

func (r *queueRig) claim(c domain.Caller, in ops.QueueClaim) ops.ClaimAnswer {
	r.t.Helper()
	got, err := r.h.ClaimTask(r.ctx, c, in)
	if err != nil {
		r.t.Fatalf("claim %+v: %v", in, err)
	}
	return got
}

func (r *queueRig) beat(c domain.Caller, a ops.AttemptView) (ops.AttemptAnswer, error) {
	return r.h.Heartbeat(r.ctx, c, ops.AttemptCall{Attempt: a.Attempt.ID.String()})
}

func (r *queueRig) sweep() int {
	r.t.Helper()
	n, err := r.h.SweepLeases(r.ctx, r.started)
	if err != nil {
		r.t.Fatal(err)
	}
	return n
}

// errOf is a call's error, its answer dropped.
func errOf[T any](_ T, err error) error { return err }

// refused fails the test unless err is a refusal with code want.
func (r *queueRig) refused(what string, want domain.Code, err error) {
	r.t.Helper()
	if code(err) != want {
		r.t.Errorf("%s: %v, want %s", what, err, want)
	}
}

// pull claims from lane n times as one and returns the keys, each claim checked as a plain pull.
func (r *queueRig) pull(lane string, n int) []string {
	r.t.Helper()
	var got []string
	for range n {
		a := r.claim(r.one, ops.QueueClaim{Lane: new(lane)})
		if !a.Claimed || a.Accepted || a.Task.Status != domain.StatusClaimed || a.Attempt.Holder != "agent-1" || a.Bundle == nil {
			r.t.Fatalf("claim: %+v", a)
		}
		got = append(got, a.Task.Key)
	}
	return got
}

// expiresOnTime moves the clock to a second before the lease runs out, where a sweep ends nothing,
// then to the end, where one sweep ends it and a second ends nothing more.
func (r *queueRig) expiresOnTime() {
	r.t.Helper()
	r.h.Clock.Advance(30*time.Minute - time.Second)
	if n := r.sweep(); n != 0 {
		r.t.Fatalf("the sweep ended %d before the lease ran out", n)
	}
	r.h.Clock.Advance(time.Second)
	if n, again := r.sweep(), r.sweep(); n != 1 || again != 0 {
		r.t.Fatalf("sweeps ended %d then %d, want 1 then 0", n, again)
	}
}

// graceAfterStart claims a new task, lets its lease run out and finds that a sweep a minute after
// the process started ends nothing (the grace after a start).
func (r *queueRig) graceAfterStart() {
	r.t.Helper()
	r.ready("next", "opus", domain.PriorityNormal)
	r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.h.Clock.Advance(time.Hour)
	r.started = r.h.Clock.Now().Add(-time.Minute)
	if n := r.sweep(); n != 0 {
		r.t.Errorf("the sweep ended %d during the grace after a start", n)
	}
}

// expireTwice lets two more leases on lane's next task run out, claiming it again after each sweep.
func (r *queueRig) expireTwice(lane string) {
	for range 2 {
		r.h.Clock.Advance(31 * time.Minute)
		r.sweep()
		if c := r.claim(r.two, ops.QueueClaim{Lane: new(lane)}); !c.Claimed {
			return
		}
	}
}

func code(err error) domain.Code {
	if r, ok := domain.RefusalOf(err); ok {
		return r.Code
	}
	return ""
}

// C-01, C-02, LN-1, LN-2: a pull takes the first eligible task by priority then ordinal; any is
// every lane's; accepted lanes serve only when asked and when the lane has nothing; nothing ready is
// an answer that says what waits.
func TestQueueClaimPullsInTheOneOrder(t *testing.T) {
	r := newQueueRig(t)
	normal := r.ready("normal", "opus", domain.PriorityNormal)
	urgent := r.ready("urgent", "opus", domain.PriorityUrgent)
	anyTask := r.ready("any", "any", domain.PriorityHigh)
	sonnet := r.ready("sonnet", "sonnet", domain.PriorityUrgent)
	if got, want := r.pull("opus", 3), []string{urgent.Key, anyTask.Key, normal.Key}; !slices.Equal(got, want) {
		t.Errorf("pull order %v, want %v", got, want)
	}
	if a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")}); a.Claimed || a.Waiting == nil {
		t.Errorf("nothing ready: %+v", a)
	}
	if a := r.claim(r.one, ops.QueueClaim{Lane: new("opus"), IncludeAccepted: true}); !a.Claimed || !a.Accepted || a.Task.ID != sonnet.ID ||
		a.Attempt.Attempt.Lane != "opus" || a.Attempt.Attempt.TaskLane != "sonnet" {
		t.Errorf("accepted lane: %+v", a)
	}
	_, err := r.h.ClaimTask(r.ctx, r.one, ops.QueueClaim{Lane: new("gpt")})
	if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeValidationFailed || rf.Fields[0].Field != "lane" {
		t.Errorf("an unknown lane: %v", err)
	}
	r.refused("no lane and no task", domain.CodeValidationFailed, errOf(r.h.ClaimTask(r.ctx, r.one, ops.QueueClaim{})))
}

// CL-5: a claim for another holder needs dispatch, and the holder must be an enabled actor.
func TestQueueClaimForAnotherHolder(t *testing.T) {
	r := newQueueRig(t)
	r.ready("work", "opus", domain.PriorityNormal)
	r.refused("an agent claiming for another", domain.CodeForbidden, errOf(r.h.ClaimTask(r.ctx, r.one, ops.QueueClaim{Lane: new("opus"), Holder: new("agent-2")})))
	if _, err := r.h.DisableActor(r.ctx, ownerOnUI, ops.ActorDisableInput{Handle: "agent-3"}); err != nil {
		t.Fatal(err)
	}
	for _, holder := range []string{"agent-3", "nobody"} {
		if err := errOf(r.h.ClaimTask(r.ctx, ownerOnUI, ops.QueueClaim{Lane: new("opus"), Holder: new(holder)})); code(err) == "" {
			t.Errorf("a claim for %s: %v", holder, err)
		}
	}
	if a := r.claim(ownerOnUI, ops.QueueClaim{Lane: new("opus"), Holder: new("agent-2")}); !a.Claimed || a.Attempt.Holder != "agent-2" || a.Attempt.ClaimedBy != domain.OwnerHandle {
		t.Errorf("a dispatched claim: %+v", a)
	}
}

// CL-5, 08#2.1: a dispatcher without consume (Conductor: read, produce, dispatch, relay) claims for
// a named holder, but not for itself.
func TestQueueClaimByADispatcherWithoutConsume(t *testing.T) {
	r := newQueueRig(t)
	saved, err := r.h.SaveActor(r.ctx, ownerOnUI, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "conductor", DisplayName: "Conductor", Kind: domain.ActorAgent, AgentKind: new("claude-code"),
		Capabilities: []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapDispatch, domain.CapRelay},
	}})
	if err != nil {
		t.Fatal(err)
	}
	r.ready("work", "opus", domain.PriorityNormal)
	crew := domain.Caller{ActorID: saved.Actor.ID, Surface: domain.SurfaceAPI, RequestID: "r"}
	r.refused("a dispatcher claiming for itself", domain.CodeForbidden, errOf(r.h.ClaimTask(r.ctx, crew, ops.QueueClaim{Lane: new("opus")})))
	if a := r.claim(crew, ops.QueueClaim{Lane: new("opus"), Holder: new("agent-2")}); !a.Claimed || a.Attempt.Holder != "agent-2" || a.Attempt.ClaimedBy != "conductor" {
		t.Errorf("a dispatched claim without consume: %+v", a)
	}
}

// C-01 criterion 5, CL-2, 02#18: an archived lane gives no claims; a task for another kind of
// agent waits and says so; a lane's own lease length wins over the setting.
func TestQueueClaimLanesKindsAndLeases(t *testing.T) {
	r := newQueueRig(t)
	if _, err := r.h.ArchiveLane(r.ctx, ownerOnUI, ops.LaneArchiveInput{Key: "sonnet"}); err != nil {
		t.Fatal(err)
	}
	r.refused("an archived lane", domain.CodeValidationFailed, errOf(r.h.ClaimTask(r.ctx, r.one, ops.QueueClaim{Lane: new("sonnet")})))
	other, err := r.h.CreateTask(r.ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": "smoke", "goal": "g", "lane": "opus", "agent_kind": "ergon-smoke"}})
	if err == nil {
		other, err = r.h.ReadyTask(r.ctx, ownerOnUI, ops.TaskReady{Task: other.Key})
	}
	if err != nil {
		t.Fatal(err)
	}
	later, err := r.h.CreateTask(r.ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{
		"title": "later", "goal": "g", "lane": "opus", "not_before": r.h.Clock.Now().Add(time.Hour),
	}})
	if err == nil {
		_, err = r.h.ReadyTask(r.ctx, ownerOnUI, ops.TaskReady{Task: later.Key})
	}
	if err != nil {
		t.Fatal(err)
	}
	if a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")}); a.Claimed || a.Waiting[domain.NotEligibleNotBefore] != 1 {
		t.Errorf("a task for another kind of agent and one not yet due: %+v", a)
	}
	_, err = r.h.ClaimTask(r.ctx, r.one, ops.QueueClaim{Task: new(other.Key)})
	if rf, ok := domain.RefusalOf(err); !ok || !slices.Contains(rf.NotEligibleBecause, domain.NotEligibleAgentKind) {
		t.Errorf("a claim by id of a task for another kind: %v", err)
	}
	if _, err = r.h.SaveLane(r.ctx, ownerOnUI, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "short", Name: "Short", LeaseSeconds: new(int64(600))}}); err != nil {
		t.Fatal(err)
	}
	r.ready("quick", "short", domain.PriorityNormal)
	if a := r.claim(r.one, ops.QueueClaim{Lane: new("short")}); !a.Lease.ExpiresAt.Equal(r.h.Clock.Now().Add(10 * time.Minute)) {
		t.Errorf("the lane's lease: %+v", a.Lease)
	}
}

// A lease length stored before there was an upper bound is still read as it is, and a claim counts
// it as the bound instead of overflowing (ERG-2287).
func TestAStoredLeaseOverTheBoundCountsAsTheBound(t *testing.T) {
	r := newQueueRig(t)
	huge := "9223372036854775807"
	for _, key := range []string{"lease.seconds", "lease.late_after_seconds"} {
		if err := r.h.Store.PutSetting(r.ctx, key, json.RawMessage(huge), r.started); err != nil {
			t.Fatal(err)
		}
	}
	long := domain.Lane{ID: harness.CountingID(900), Key: "long", Name: "Long", AcceptsFrom: []string{}, LeaseSeconds: new(int64(math.MaxInt64))}
	if err := r.h.Store.PutLane(r.ctx, long); err != nil {
		t.Fatal(err)
	}
	for _, lane := range []string{"opus", "long"} {
		r.ready("work", lane, domain.PriorityNormal)
		a := r.claim(r.one, ops.QueueClaim{Lane: &lane})
		if !a.Claimed || !a.Lease.ExpiresAt.Equal(r.h.Clock.Now().Add(24*time.Hour)) || a.Lease.LateAfterSeconds != 365*86400 {
			t.Errorf("%s: %+v", lane, a.Lease)
		}
		if s, err := r.h.SummarizeFlow(r.ctx, ownerOnUI, ops.FlowQuery{Attention: 5}); err != nil || len(s.Attention) != 0 {
			t.Errorf("%s: fresh work needs attention: %+v %v", lane, s.Attention, err)
		}
	}
	r.h.Clock.Advance(time.Hour)
	if n := r.sweep(); n != 0 {
		t.Errorf("%d live leases ended", n)
	}
	meta, err := r.h.DescribeMeta(r.ctx, ownerOnUI)
	i := slices.IndexFunc(meta.Settings, func(s ops.SettingValue) bool { return s.Key == "lease.seconds" })
	if err != nil || i < 0 || string(meta.Settings[i].Value) != huge {
		t.Errorf("lease.seconds as stored: %+v %v", meta.Settings, err)
	}
}

// The heartbeat interval and the number of expired attempts stored before their upper bounds count
// as the bounds: the sweep waits an hour after a start, not for years, and one expired attempt
// does not block its task (ERG-2321).
func TestStoredSweepSettingsOverTheirBoundsCountAsTheBounds(t *testing.T) {
	r := newQueueRig(t)
	for _, key := range []string{"lease.heartbeat_seconds", "lease.max_expired_attempts"} {
		if err := r.h.Store.PutSetting(r.ctx, key, json.RawMessage("9223372036854775807"), r.started); err != nil {
			t.Fatal(err)
		}
	}
	lane := "opus"
	tk := r.ready("work", lane, domain.PriorityNormal)
	if a := r.claim(r.one, ops.QueueClaim{Lane: &lane}); !a.Claimed || a.Lease.HeartbeatSeconds != 3600 {
		t.Fatalf("the lease: %+v", a.Lease)
	}
	r.started = r.h.Clock.Now()
	r.h.Clock.Advance(59 * time.Minute)
	if n := r.sweep(); n != 0 {
		t.Errorf("%d attempts ended within the hour after a start", n)
	}
	r.h.Clock.Advance(time.Minute)
	if n := r.sweep(); n != 1 {
		t.Errorf("%d attempts ended an hour after a start, want 1", n)
	}
	got, err := r.h.GetTask(r.ctx, ownerOnUI, tk.Key)
	if err != nil || got.Status != domain.StatusReady {
		t.Errorf("after one expired attempt: %s %v, want ready", got.Status, err)
	}
}

// F-1: a Producer takes a task back from its holder with force (outcome cancelled); a token
// without produce cannot.
func TestAttemptReleaseWithForce(t *testing.T) {
	r := newQueueRig(t)
	r.ready("work", "opus", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	release := ops.AttemptRelease{Attempt: a.Attempt.Attempt.ID.String(), Reason: new("take back"), Force: true}
	scoped := r.two
	scoped.Scopes = []domain.Capability{domain.CapRead}
	r.refused("force with a read token", domain.CodeForbidden, errOf(r.h.ReleaseAttempt(r.ctx, scoped, release)))
	rel, err := r.h.ReleaseAttempt(r.ctx, r.two, release)
	if err != nil || *rel.Attempt.Attempt.Outcome != domain.OutcomeCancelled || rel.Task.Status != domain.StatusReady {
		t.Fatalf("force release: %+v %v", rel, err)
	}
}

// C-03: a claim by id takes a ready task as a pull would; a held one is refused with its holder; a
// task that is not ready is refused not_eligible with why.
func TestQueueClaimByID(t *testing.T) {
	r := newQueueRig(t)
	first, second := r.ready("first", "opus", domain.PriorityUrgent), r.ready("second", "opus", domain.PriorityLow)
	if a := r.claim(r.one, ops.QueueClaim{Task: new(second.Key)}); !a.Claimed || a.Task.ID != second.ID || a.Attempt.Attempt.Number != 1 {
		t.Fatalf("claim by id: %+v", a)
	}
	_, err := r.h.ClaimTask(r.ctx, r.two, ops.QueueClaim{Task: new(second.Key)})
	if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeTaskHeld || rf.Holder != "agent-1" || rf.LeaseExpiresAt == nil {
		t.Errorf("a held task: %v", err)
	}
	if err = errOf(r.h.BlockTask(r.ctx, ownerOnUI, ops.TaskBlock{Task: first.Key, Reason: new("wait")})); err != nil {
		t.Fatal(err)
	}
	_, err = r.h.ClaimTask(r.ctx, r.two, ops.QueueClaim{Task: new(first.Key)})
	if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeNotEligible || !slices.Equal(rf.NotEligibleBecause, []string{"status"}) {
		t.Errorf("a blocked task: %v", err)
	}
}

// C-04, C-05, T-06, T-07: start, heartbeat and release by the holder; another is refused.
func TestAttemptStartHeartbeatRelease(t *testing.T) {
	r := newQueueRig(t)
	task := r.ready("work", "opus", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus"), WorkerLabel: new("alpha")})
	if a.Lease.HeartbeatSeconds != 300 || !a.Lease.ExpiresAt.Equal(r.h.Clock.Now().Add(30*time.Minute)) || *a.Attempt.Attempt.WorkerLabel != "alpha" {
		t.Errorf("lease terms: %+v", a.Lease)
	}
	id := ops.AttemptCall{Attempt: a.Attempt.Attempt.ID.String()}
	r.refused("start by another", domain.CodeForbidden, errOf(r.h.StartAttempt(r.ctx, r.two, id)))
	started, err := r.h.StartAttempt(r.ctx, r.one, id)
	if err != nil || started.Task.Status != domain.StatusInProgress || started.Attempt.Attempt.State != domain.AttemptRunning {
		t.Fatalf("start: %+v %v", started, err)
	}
	r.h.Clock.Advance(20 * time.Minute)
	beat, err := r.h.Heartbeat(r.ctx, r.one, ops.AttemptCall{Attempt: id.Attempt, ProgressNote: new("half way")})
	if err != nil || !beat.Lease.ExpiresAt.Equal(r.h.Clock.Now().Add(30*time.Minute)) || *beat.Attempt.Attempt.ProgressNote != "half way" {
		t.Fatalf("heartbeat: %+v %v", beat, err)
	}
	r.refused("release without a reason", domain.CodeValidationFailed, errOf(r.h.ReleaseAttempt(r.ctx, r.one, ops.AttemptRelease{Attempt: id.Attempt})))
	r.refused("release by another without force", domain.CodeTaskHeld, errOf(r.h.ReleaseAttempt(r.ctx, r.two, ops.AttemptRelease{Attempt: id.Attempt, Reason: new("mine")})))
	rel, err := r.h.ReleaseAttempt(r.ctx, r.one, ops.AttemptRelease{Attempt: id.Attempt, Reason: new("no free worker")})
	if err != nil || rel.Task.Status != domain.StatusReady || rel.Task.Ordinal != task.Ordinal || *rel.Attempt.Attempt.Outcome != domain.OutcomeReleased || rel.Lease != nil {
		t.Fatalf("release: %+v %v", rel, err)
	}
	r.refused("a heartbeat after the release", domain.CodeAttemptEnded, errOf(r.beat(r.one, *a.Attempt)))
}

// E4.2 with a fake clock and S-11: a lease expires on time; the sweep frees the task once; after
// a new claim a late heartbeat is refused; an expired attempt nobody took revives; the sweep ends
// nothing during the grace after a start; three expired attempts block the task.
func TestE42_LeaseExpirySweepAndRevival(t *testing.T) {
	r := newQueueRig(t)
	task := r.ready("work", "opus", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.expiresOnTime()
	got, _ := r.h.GetTask(r.ctx, ownerOnUI, task.Key)
	if got.Status != domain.StatusReady || *got.StatusReason != domain.ReasonLeaseExpired {
		t.Fatalf("after the sweep: %s", got.Status)
	}
	revived, err := r.beat(r.one, *a.Attempt)
	if err != nil || !revived.Revived || revived.Task.Status != domain.StatusClaimed || revived.Attempt.Attempt.Outcome != nil {
		t.Fatalf("revival: %+v %v", revived, err)
	}
	r.h.Clock.Advance(31 * time.Minute)
	r.sweep()
	b := r.claim(r.two, ops.QueueClaim{Lane: new("opus")})
	if !b.Claimed || b.Attempt.Attempt.Number != 2 {
		t.Fatalf("claim again: %+v", b)
	}
	_, err = r.beat(r.one, *a.Attempt)
	if rf, ok := domain.RefusalOf(err); !ok || rf.Code != domain.CodeAttemptEnded || rf.CurrentHolder != "agent-2" || rf.Outcome != "expired" {
		t.Errorf("a late heartbeat: %v", err)
	}
	r.expireTwice("opus")
	got, _ = r.h.GetTask(r.ctx, ownerOnUI, task.Key)
	if got.Status != domain.StatusBlocked || *got.StatusReason != domain.ReasonAttemptsExhausted {
		t.Errorf("after three expired attempts: %s", got.Status)
	}
	r.graceAfterStart()
}

func TestClaimBudget(t *testing.T) {
	for _, tc := range []struct {
		surface domain.Surface
		budget  int
	}{
		{domain.SurfaceAPI, 1},
		{domain.SurfaceAPI, ops.BundleBudgetAPIMax + 1},
		{domain.SurfaceMCP, ops.BundleBudgetMin - 1},
		{domain.SurfaceMCP, ops.BundleBudgetMCPMax + 1},
	} {
		r := newQueueRig(t)
		x := r.ready("work", "opus", domain.PriorityNormal)
		c := r.one
		c.Surface, c.IdempotencyKey = tc.surface, "budget"
		_, err := r.h.ClaimTask(r.ctx, c, ops.QueueClaim{Task: &x.Key, MaxBytes: tc.budget})
		r.refused("invalid budget", domain.CodeValidationFailed, err)
		got, err := r.h.Store.Task(r.ctx, x.ID)
		if err != nil || got.Status != domain.StatusReady || got.CurrentAttemptID != nil || got.AttemptCount != 0 || got.LastEventSeq != x.LastEventSeq {
			t.Errorf("%s budget %d changed task: %s attempts=%d err=%v", tc.surface, tc.budget, got.Status, got.AttemptCount, err)
		}
		if _, err = r.h.Store.IdempotencyRecord(r.ctx, c.ActorID, c.IdempotencyKey); !errors.Is(err, ops.ErrNotFound) {
			t.Errorf("unexpected claim receipt: %v", err)
		}
	}
}
