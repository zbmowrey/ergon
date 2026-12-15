package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestLeaseStateIsReadFromTheClock(t *testing.T) {
	claimed := fixedNow()
	lease, late := 30*time.Minute, 10*time.Minute
	a := domain.Attempt{State: domain.AttemptClaimed, ClaimedAt: claimed, LeaseExpiresAt: new(claimed.Add(lease))}
	cases := []struct {
		at   time.Duration
		want domain.LeaseState
	}{{0, "live"}, {late - time.Second, "live"}, {late, "late"}, {lease - time.Second, "late"}, {lease, "expired"}}
	for _, c := range cases {
		if got := a.LeaseStateAt(claimed.Add(c.at), late); got != c.want {
			t.Errorf("at +%v: %s, want %s", c.at, got, c.want)
		}
	}
	a.Renew(claimed.Add(20*time.Minute), lease)
	if got := a.LeaseStateAt(claimed.Add(25*time.Minute), late); got != "live" || a.HeartbeatCount != 1 {
		t.Errorf("after a heartbeat at +20m, +25m reads %s (beats %d)", got, a.HeartbeatCount)
	}
	a.State = domain.AttemptWaiting
	if got := a.LeaseStateAt(claimed.Add(time.Hour), late); got != "stopped" {
		t.Errorf("waiting: %s", got)
	}
	a.End(domain.OutcomeReleased, uuid.Nil, new("no worker"), claimed)
	if got := a.LeaseStateAt(claimed, late); got != "none" || a.LeaseExpiresAt != nil || a.Open() {
		t.Errorf("ended: %s, lease %v", got, a.LeaseExpiresAt)
	}
}

func TestOnlyTheLatestUntouchedExpiredAttemptRevives(t *testing.T) {
	ended := fixedNow()
	expired := func() domain.Attempt {
		a := domain.Attempt{Number: 2, State: domain.AttemptRunning, StartedAt: new(ended.Add(-time.Hour))}
		a.End(domain.OutcomeExpired, domain.SystemActorID(), nil, ended)
		return a
	}
	task := func(change func(*domain.Task)) domain.Task {
		t := domain.Task{Status: "ready", StatusReason: new(domain.ReasonLeaseExpired), StatusChangedAt: ended, AttemptCount: 2}
		if change != nil {
			change(&t)
		}
		return t
	}
	cases := []struct {
		name string
		task domain.Task
		want bool
	}{
		{"untouched", task(nil), true},
		{"blocked by the sweep", task(func(t *domain.Task) { t.Status, t.StatusReason = "blocked", new(domain.ReasonAttemptsExhausted) }), true},
		{"claimed again", task(func(t *domain.Task) { t.AttemptCount = 3 }), false},
		{"moved since", task(func(t *domain.Task) { t.StatusChangedAt = ended.Add(time.Second) }), false},
		{"held by another", task(func(t *domain.Task) { t.CurrentAttemptID = new(uuid.Nil) }), false},
		{"released, not expired", task(func(t *domain.Task) { t.StatusReason = new(domain.ReasonReleased) }), false},
	}
	for _, c := range cases {
		a := expired()
		if got := a.Revivable(&c.task); got != c.want {
			t.Errorf("%s: revivable %v", c.name, got)
		}
	}
	a := expired()
	a.Revive(ended.Add(time.Minute), time.Hour)
	if a.State != domain.AttemptRunning || a.Outcome != nil || a.EndedAt != nil || !a.LeaseExpiresAt.Equal(ended.Add(61*time.Minute)) {
		t.Errorf("revived: %+v", a)
	}
}

func TestAnAttemptRefusalNamesWhatACallerActsOn(t *testing.T) {
	a := domain.Attempt{ID: uuid.MustParse("01900000-0000-7000-8000-0000000000aa"), LeaseExpiresAt: new(fixedNow())}
	r, _ := domain.RefusalOf(domain.TaskHeldError("held", "opus-1", &a))
	if r.Code != domain.CodeTaskHeld || r.Holder != "opus-1" || r.Attempt != a.ID.String() || !r.LeaseExpiresAt.Equal(fixedNow()) {
		t.Errorf("task_held: %+v", r)
	}
	a.End(domain.OutcomeExpired, domain.SystemActorID(), nil, fixedNow())
	r, _ = domain.RefusalOf(domain.AttemptEndedError(&a, "system", "sonnet-2"))
	if r.Code != domain.CodeAttemptEnded || r.Outcome != "expired" || r.EndedBy != "system" || r.CurrentHolder != "sonnet-2" {
		t.Errorf("attempt_ended: %+v", r)
	}
	if !a.IsActor(uuid.Nil) || a.IsActor(domain.OwnerActorID()) {
		t.Error("IsActor")
	}
	before := a
	a.ProgressNote, a.ProgressAt = new("half way"), new(fixedNow())
	if got := domain.AttemptChanges(&before, &a); len(got) != 2 || got[0].Field != "progress_note" {
		t.Errorf("AttemptChanges: %+v", got)
	}
}
