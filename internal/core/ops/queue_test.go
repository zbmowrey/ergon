package ops_test

import (
	"context"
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

func newQueueRig(t *testing.T) *queueRig {
	t.Helper()
	r := &queueRig{
		h: harness.NewCore(t), ctx: context.Background(), t: t,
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
	var got []string
	for range 3 {
		a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
		if !a.Claimed || a.Accepted || a.Task.Status != domain.StatusClaimed || a.Attempt.Holder != "agent-1" || a.Bundle == nil {
			t.Fatalf("claim: %+v", a)
		}
		got = append(got, a.Task.Key)
	}
	if want := []string{urgent.Key, anyTask.Key, normal.Key}; !slices.Equal(got, want) {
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
	if _, err := r.h.ClaimTask(r.ctx, r.one, ops.QueueClaim{}); code(err) != domain.CodeValidationFailed {
		t.Errorf("no lane and no task: %v", err)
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
	if _, err := r.h.BlockTask(r.ctx, ownerOnUI, ops.TaskBlock{Task: first.Key, Reason: new("wait")}); err != nil {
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
	if _, err := r.h.StartAttempt(r.ctx, r.two, id); code(err) != domain.CodeForbidden {
		t.Errorf("start by another: %v", err)
	}
	started, err := r.h.StartAttempt(r.ctx, r.one, id)
	if err != nil || started.Task.Status != domain.StatusInProgress || started.Attempt.Attempt.State != domain.AttemptRunning {
		t.Fatalf("start: %+v %v", started, err)
	}
	r.h.Clock.Advance(20 * time.Minute)
	beat, err := r.h.Heartbeat(r.ctx, r.one, ops.AttemptCall{Attempt: id.Attempt, ProgressNote: new("half way")})
	if err != nil || !beat.Lease.ExpiresAt.Equal(r.h.Clock.Now().Add(30*time.Minute)) || *beat.Attempt.Attempt.ProgressNote != "half way" {
		t.Fatalf("heartbeat: %+v %v", beat, err)
	}
	if _, err := r.h.ReleaseAttempt(r.ctx, r.one, ops.AttemptRelease{Attempt: id.Attempt}); code(err) != domain.CodeValidationFailed {
		t.Errorf("release without a reason: %v", err)
	}
	if _, err := r.h.ReleaseAttempt(r.ctx, r.two, ops.AttemptRelease{Attempt: id.Attempt, Reason: new("mine")}); code(err) != domain.CodeTaskHeld {
		t.Errorf("release by another without force: %v", err)
	}
	rel, err := r.h.ReleaseAttempt(r.ctx, r.one, ops.AttemptRelease{Attempt: id.Attempt, Reason: new("no free worker")})
	if err != nil || rel.Task.Status != domain.StatusReady || rel.Task.Ordinal != task.Ordinal || *rel.Attempt.Attempt.Outcome != domain.OutcomeReleased || rel.Lease != nil {
		t.Fatalf("release: %+v %v", rel, err)
	}
	if _, err := r.beat(r.one, *a.Attempt); code(err) != domain.CodeAttemptEnded {
		t.Errorf("a heartbeat after the release: %v", err)
	}
}

// E4.2 with a fake clock and S-11: a lease expires on time; the sweep frees the task once; after
// a new claim a late heartbeat is refused; an expired attempt nobody took revives; the sweep ends
// nothing during the grace after a start; three expired attempts block the task.
func TestE42_LeaseExpirySweepAndRevival(t *testing.T) {
	r := newQueueRig(t)
	task := r.ready("work", "opus", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.h.Clock.Advance(30*time.Minute - time.Second)
	if n := r.sweep(); n != 0 {
		t.Fatalf("the sweep ended %d before the lease ran out", n)
	}
	r.h.Clock.Advance(time.Second)
	if n, again := r.sweep(), r.sweep(); n != 1 || again != 0 {
		t.Fatalf("sweeps ended %d then %d, want 1 then 0", n, again)
	}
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
	for range 2 {
		r.h.Clock.Advance(31 * time.Minute)
		r.sweep()
		if c := r.claim(r.two, ops.QueueClaim{Lane: new("opus")}); !c.Claimed {
			break
		}
	}
	got, _ = r.h.GetTask(r.ctx, ownerOnUI, task.Key)
	if got.Status != domain.StatusBlocked || *got.StatusReason != domain.ReasonAttemptsExhausted {
		t.Errorf("after three expired attempts: %s", got.Status)
	}
	r.ready("next", "opus", domain.PriorityNormal)
	r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.h.Clock.Advance(time.Hour)
	r.started = r.h.Clock.Now().Add(-time.Minute)
	if n := r.sweep(); n != 0 {
		t.Errorf("the sweep ended %d during the grace after a start", n)
	}
}
