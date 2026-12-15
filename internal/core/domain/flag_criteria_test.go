package domain_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// W6-11: the criteria of O-08 and O-09 that the flag table proves, named for tools/stories (CT-1).

// TestO08_AC2_ABlockedTaskQuietPastItsThresholdIsStuckWithThatReason: a blocked task with nothing
// changed on it or on what blocks it past the blocked threshold is stuck, and says so; activity on
// it or on a dependency inside the threshold keeps it unmarked (DV-04).
func TestO08_AC2_ABlockedTaskQuietPastItsThresholdIsStuckWithThatReason(t *testing.T) {
	now := t0.Add(4 * 24 * time.Hour)
	got := domain.Flags(domain.FlagFacts{Task: task(domain.StatusBlocked)}, th, now)
	if got.Attention != domain.AttentionStuck || len(got.Flags) == 0 || got.Flags[0].Code != domain.FlagAging ||
		got.Flags[0].Message != "blocked, nothing changed for 4 d, stuck after 3 d" {
		t.Fatalf("quiet blocked task: %+v; want stuck, aging, \"blocked, nothing changed for 4 d, stuck after 3 d\"", got)
	}
	moved := task(domain.StatusInProgress, func(d *domain.Task) { d.LastActivityAt = t0.Add(90 * time.Hour) })
	if got := domain.Flags(domain.FlagFacts{Task: task(domain.StatusBlocked), Dependencies: []domain.Task{moved}}, th, now); got.Attention == domain.AttentionStuck {
		t.Errorf("blocked task whose dependency moved: %+v; want not stuck", got)
	}
	touched := task(domain.StatusBlocked, func(d *domain.Task) { d.LastActivityAt = t0.Add(80 * time.Hour) })
	if got := domain.Flags(domain.FlagFacts{Task: touched}, th, now); got.Attention == domain.AttentionStuck {
		t.Errorf("blocked task with a recent comment: %+v; want not stuck", got)
	}
}

// TestO08_AC3_TheReasonIsInWordsFromRecordedFacts: the stuck reason is a sentence computed from the
// attempt's recorded heartbeat and the clock, and holds since the threshold was crossed.
func TestO08_AC3_TheReasonIsInWordsFromRecordedFacts(t *testing.T) {
	for _, c := range []struct {
		now   time.Duration
		words string
	}{{14 * time.Minute, "no heartbeat for 14 min"}, {25 * time.Minute, "no heartbeat for 25 min"}} {
		got := domain.Flags(domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(0)}}, th, t0.Add(c.now))
		if len(got.Flags) == 0 || got.Flags[0].Code != domain.FlagHeartbeatLate || got.Flags[0].Message != c.words {
			t.Fatalf("at %v: %+v; want %q", c.now, got.Flags, c.words)
		}
		if since := got.Flags[0].Since; !since.Equal(t0.Add(th.LateAfter)) {
			t.Errorf("at %v: since %v; want the last heartbeat plus the late threshold, %v", c.now, since, t0.Add(th.LateAfter))
		}
	}
}

// TestO09_AC3_DoneDroppedAndNeedsOwnerAreNeverSlow: closed tasks and tasks waiting on the owner carry
// no slow marker however long they stay.
func TestO09_AC3_DoneDroppedAndNeedsOwnerAreNeverSlow(t *testing.T) {
	for _, s := range []domain.Status{domain.StatusDone, domain.StatusDropped, domain.StatusNeedsOwner} {
		got := domain.Flags(domain.FlagFacts{Task: task(s)}, th, t0.Add(60*24*time.Hour))
		if got.Attention != domain.AttentionNone {
			t.Errorf("%s after 60 d: %+v; want no attention", s, got)
		}
	}
}
