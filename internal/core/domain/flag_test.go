package domain_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// W6-01: a table test per flag of 02#15, each on, off, and cleared by the data.

var (
	t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	th = domain.FlagThresholds{
		LateAfter: 10 * time.Minute, StartAfter: 5 * time.Minute, OverExpectedFactor: 1.5, RetriedAfter: 2,
		Aging: map[domain.Status]domain.Aging{
			domain.StatusInbox: {Slow: 48 * time.Hour, Stuck: 168 * time.Hour, DefaultSlow: true}, domain.StatusInProgress: {Slow: 2 * time.Hour, Stuck: 8 * time.Hour, DefaultSlow: true},
			domain.StatusBlocked: {Slow: 24 * time.Hour, Stuck: 72 * time.Hour, DefaultSlow: true}, domain.StatusNeedsOwner: {},
		},
	}
)

func at(d time.Duration) *time.Time { return new(t0.Add(d)) }

// task is a task in status since t0, active at t0.
func task(s domain.Status, change ...func(*domain.Task)) domain.Task {
	t := domain.Task{Key: "ERG-1", Status: s, StatusChangedAt: t0, LastActivityAt: t0}
	for _, c := range change {
		c(&t)
	}
	return t
}

// attempt is an open running attempt claimed at t0 with a 30-minute lease, last heartbeat at beat.
func attempt(beat time.Duration) domain.Attempt {
	return domain.Attempt{Number: 1, State: domain.AttemptRunning, ClaimedAt: t0, StartedAt: at(0), LastHeartbeatAt: at(beat), LeaseExpiresAt: at(beat + 30*time.Minute)}
}

func TestEachFlagIsOnOffAndClearedByTheData(t *testing.T) {
	ended := domain.Attempt{Number: 1, State: domain.AttemptEnded, ClaimedAt: t0, StaleCallCount: 2, StaleCallAt: at(time.Minute)}
	dropped := domain.Task{Key: "ERG-2", Status: domain.StatusDropped, StatusChangedAt: t0, LastActivityAt: t0}
	for _, c := range []struct {
		name  string
		facts domain.FlagFacts
		now   time.Duration
		want  domain.FlagCode
		on    bool
		words string
	}{
		{"heartbeat late", domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(0)}}, 14 * time.Minute, domain.FlagHeartbeatLate, true, "no heartbeat for 14 min"},
		{"heartbeat in time", domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(0)}}, 9 * time.Minute, domain.FlagHeartbeatLate, false, ""},
		{"heartbeat late, cleared by a beat", domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(13 * time.Minute)}}, 14 * time.Minute, domain.FlagHeartbeatLate, false, ""},
		{"heartbeat late, held holder (C-18)", domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(0)}, Held: true}, 14 * time.Minute, domain.FlagHeartbeatLate, false, ""},
		{"lease expired", domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(0)}}, 33 * time.Minute, domain.FlagLeaseExpired, true, "lease ran out 3 min ago"},
		{"lease expired, renewed", domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(20 * time.Minute)}}, 33 * time.Minute, domain.FlagLeaseExpired, false, ""},
		{"needs owner never late (CL-7)", domain.FlagFacts{Task: task(domain.StatusNeedsOwner), Attempts: []domain.Attempt{attempt(0)}}, 14 * time.Minute, domain.FlagHeartbeatLate, false, ""},
		{"needs owner never expired (CL-7)", domain.FlagFacts{Task: task(domain.StatusNeedsOwner), Attempts: []domain.Attempt{attempt(0)}}, 40 * time.Minute, domain.FlagLeaseExpired, false, ""},
		{"attempts exhausted", domain.FlagFacts{Task: task(domain.StatusBlocked, func(t *domain.Task) { t.StatusReason = new(domain.ReasonAttemptsExhausted) })}, time.Minute, domain.FlagAttemptsExhausted, true, "blocked: every attempt ran out of lease"},
		{"blocked for another reason", domain.FlagFacts{Task: task(domain.StatusBlocked, func(t *domain.Task) { t.StatusReason = new(domain.ReasonManual) })}, time.Minute, domain.FlagAttemptsExhausted, false, ""},
		{"dependency dropped", domain.FlagFacts{Task: task(domain.StatusReady), Dependencies: []domain.Task{dropped}}, time.Minute, domain.FlagDependencyDropped, true, "depends on ERG-2, which was dropped"},
		{"dependency open", domain.FlagFacts{Task: task(domain.StatusReady), Dependencies: []domain.Task{task(domain.StatusReady)}}, time.Minute, domain.FlagDependencyDropped, false, ""},
		{"stale calls", domain.FlagFacts{Task: task(domain.StatusReady), Attempts: []domain.Attempt{ended}}, time.Hour, domain.FlagStaleCalls, true, "a worker that lost the task is still calling (2 refused)"},
		{"no stale calls", domain.FlagFacts{Task: task(domain.StatusReady), Attempts: []domain.Attempt{{Number: 1, State: domain.AttemptEnded}}}, time.Hour, domain.FlagStaleCalls, false, ""},
		{"stale calls on a closed task", domain.FlagFacts{Task: task(domain.StatusDone), Attempts: []domain.Attempt{ended}}, time.Hour, domain.FlagStaleCalls, false, ""},
		{"aging slow", domain.FlagFacts{Task: task(domain.StatusInProgress)}, 3 * time.Hour, domain.FlagAging, true, "in progress 3 h, slow after 2 h (default threshold)"},
		{"aging stuck", domain.FlagFacts{Task: task(domain.StatusInbox)}, 8 * 24 * time.Hour, domain.FlagAging, true, "inbox 8 d, stuck after 7 d"},
		{"aging young", domain.FlagFacts{Task: task(domain.StatusInProgress)}, time.Hour, domain.FlagAging, false, ""},
		{"aging, needs owner off (O-09 c3)", domain.FlagFacts{Task: task(domain.StatusNeedsOwner)}, 30 * 24 * time.Hour, domain.FlagAging, false, ""},
		{"blocked, quiet (DV-04)", domain.FlagFacts{Task: task(domain.StatusBlocked)}, 4 * 24 * time.Hour, domain.FlagAging, true, "blocked, nothing changed for 4 d, stuck after 3 d"},
		{"blocked, a dependency moved (DV-04)", domain.FlagFacts{Task: task(domain.StatusBlocked), Dependencies: []domain.Task{task(domain.StatusInProgress, func(t *domain.Task) { t.LastActivityAt = t0.Add(90 * time.Hour) })}}, 4 * 24 * time.Hour, domain.FlagAging, false, ""},
		{"blocked, a comment (DV-04)", domain.FlagFacts{Task: task(domain.StatusBlocked, func(t *domain.Task) { t.LastActivityAt = t0.Add(80 * time.Hour) })}, 4 * 24 * time.Hour, domain.FlagAging, false, ""},
		{"not started", domain.FlagFacts{Task: task(domain.StatusClaimed)}, 7 * time.Minute, domain.FlagNotStarted, true, "claimed 7 min ago and not started"},
		{"started in time", domain.FlagFacts{Task: task(domain.StatusClaimed)}, 4 * time.Minute, domain.FlagNotStarted, false, ""},
		{"over expected", domain.FlagFacts{Task: task(domain.StatusInProgress, func(t *domain.Task) { t.ExpectedMinutes = new(int64(60)) }), Attempts: []domain.Attempt{attempt(94 * time.Minute)}}, 95 * time.Minute, domain.FlagOverExpected, true, "running 95 min, expected 60 min"},
		{"within expected", domain.FlagFacts{Task: task(domain.StatusInProgress, func(t *domain.Task) { t.ExpectedMinutes = new(int64(60)) }), Attempts: []domain.Attempt{attempt(80 * time.Minute)}}, 85 * time.Minute, domain.FlagOverExpected, false, ""},
		{"within an estimate stored before its bound (ERG-2321)", domain.FlagFacts{Task: task(domain.StatusInProgress, func(t *domain.Task) { t.ExpectedMinutes = new(int64(math.MaxInt64)) }), Attempts: []domain.Attempt{attempt(80 * time.Minute)}}, 85 * time.Minute, domain.FlagOverExpected, false, ""},
		{"over an estimate stored before its bound (ERG-2321)", domain.FlagFacts{Task: task(domain.StatusInProgress, func(t *domain.Task) { t.ExpectedMinutes = new(int64(math.MaxInt64)) }), Attempts: []domain.Attempt{attempt(0)}}, 548 * 24 * time.Hour, domain.FlagOverExpected, true, "running 548 d, expected 9223372036854775807 min"},
		{"no estimate", domain.FlagFacts{Task: task(domain.StatusInProgress), Attempts: []domain.Attempt{attempt(94 * time.Minute)}}, 95 * time.Minute, domain.FlagOverExpected, false, ""},
		{"retried", domain.FlagFacts{Task: task(domain.StatusReady, func(t *domain.Task) { t.AttemptCount = 2 })}, time.Minute, domain.FlagRetried, true, "2 attempts so far"},
		{"tried once", domain.FlagFacts{Task: task(domain.StatusReady, func(t *domain.Task) { t.AttemptCount = 1 })}, time.Minute, domain.FlagRetried, false, ""},
		{"overdue", domain.FlagFacts{Task: task(domain.StatusReady, func(t *domain.Task) { t.DueAt = at(0) })}, 50 * time.Hour, domain.FlagOverdue, true, "overdue by 2 d"},
		{"due later", domain.FlagFacts{Task: task(domain.StatusReady, func(t *domain.Task) { t.DueAt = at(60 * time.Hour) })}, 50 * time.Hour, domain.FlagOverdue, false, ""},
		{"overdue but done", domain.FlagFacts{Task: task(domain.StatusDone, func(t *domain.Task) { t.DueAt = at(0) })}, 50 * time.Hour, domain.FlagOverdue, false, ""},
	} {
		got := domain.Flags(c.facts, th, t0.Add(c.now))
		i := slices.IndexFunc(got.Flags, func(f domain.Flag) bool { return f.Code == c.want })
		switch {
		case (i >= 0) != c.on:
			t.Errorf("%s: %s on = %v; want %v (flags %+v)", c.name, c.want, i >= 0, c.on, got.Flags)
		case c.on && got.Flags[i].Message != c.words:
			t.Errorf("%s: %s says %q; want %q", c.name, c.want, got.Flags[i].Message, c.words)
		case c.on && got.Flags[i].Since.After(t0.Add(c.now)):
			t.Errorf("%s: %s holds since %v, after now", c.name, c.want, got.Flags[i].Since)
		}
	}
}

func TestAttentionIsTheWorstLevel(t *testing.T) {
	stale := domain.Attempt{Number: 1, State: domain.AttemptEnded, StaleCallCount: 1, StaleCallAt: at(0)}
	late := domain.Flags(domain.FlagFacts{Task: task(domain.StatusReady, func(t *domain.Task) { t.AttemptCount = 2 }), Attempts: []domain.Attempt{stale}}, th, t0.Add(time.Hour))
	if late.Attention != domain.AttentionStuck || late.Flags[0].Level != domain.AttentionStuck || len(late.Flags) != 2 {
		t.Errorf("stale calls and retried: %+v; want stuck, stuck first", late)
	}
	if got := domain.Flags(domain.FlagFacts{Task: task(domain.StatusReady, func(t *domain.Task) { t.AttemptCount = 2 })}, th, t0); got.Attention != domain.AttentionSlow {
		t.Errorf("retried only: attention %q; want slow", got.Attention)
	}
	if got := domain.Flags(domain.FlagFacts{Task: task(domain.StatusReady)}, th, t0); got.Attention != domain.AttentionNone || len(got.Flags) != 0 {
		t.Errorf("a fresh task: %+v; want none", got)
	}
	fixed := th
	fixed.Aging = map[domain.Status]domain.Aging{domain.StatusInProgress: {Slow: 2 * time.Hour, Stuck: 8 * time.Hour}}
	if got := domain.Flags(domain.FlagFacts{Task: task(domain.StatusInProgress)}, fixed, t0.Add(3*time.Hour)); got.Flags[0].Message != "in progress 3 h, slow after 2 h" {
		t.Errorf("aging in fixed mode says %q; want no default note", got.Flags[0].Message)
	}
}

func TestSpanWords(t *testing.T) {
	for d, want := range map[time.Duration]string{30 * time.Second: "under 1 min", 14 * time.Minute: "14 min", 95 * time.Minute: "95 min", 3 * time.Hour: "3 h", 47 * time.Hour: "47 h", 50 * time.Hour: "2 d"} {
		if got := domain.Span(d); got != want {
			t.Errorf("Span(%v) = %q; want %q", d, got, want)
		}
	}
}
