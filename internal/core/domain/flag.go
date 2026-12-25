package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Attention is a task's worst flag level (02#15): stuck, else slow, else none.
type Attention string

// The attention levels; a flag's level is slow or stuck.
const (
	AttentionNone  Attention = "none"
	AttentionSlow  Attention = "slow"
	AttentionStuck Attention = "stuck"
)

// FlagCode names a problem flag of 02#15.
type FlagCode string

// The flag codes, in 02#15's order.
const (
	FlagLeaseExpired      FlagCode = "lease_expired"
	FlagHeartbeatLate     FlagCode = "heartbeat_late"
	FlagAttemptsExhausted FlagCode = "attempts_exhausted"
	FlagDependencyDropped FlagCode = "dependency_dropped"
	FlagStaleCalls        FlagCode = "stale_calls"
	FlagAging             FlagCode = "aging"
	FlagNotStarted        FlagCode = "not_started"
	FlagOverExpected      FlagCode = "over_expected"
	FlagRetried           FlagCode = "retried"
	FlagOverdue           FlagCode = "overdue"
)

// FlagCodes are the flag codes, in 02#15's order.
func FlagCodes() []FlagCode {
	return []FlagCode{
		FlagLeaseExpired, FlagHeartbeatLate, FlagAttemptsExhausted, FlagDependencyDropped, FlagStaleCalls,
		FlagAging, FlagNotStarted, FlagOverExpected, FlagRetried, FlagOverdue,
	}
}

// Flag is a fact about a task the owner should see without opening it (02#15): its code, level,
// since when it holds, and the reason in words, computed from recorded data (O-08 criterion 3).
type Flag struct {
	Code    FlagCode
	Level   Attention
	Since   time.Time
	Message string
}

// FlagSet is a task's flags, stuck ones first, and its attention.
type FlagSet struct {
	Flags     []Flag
	Attention Attention
}

// Aging is one status's ageing thresholds (07#7.3); 0 is off. DefaultSlow says Slow is the fixed
// default standing in for an adaptive one with too few stays (AG-2: "(default threshold)").
type Aging struct {
	Slow, Stuck time.Duration
	DefaultSlow bool
}

// FlagThresholds are the settings the flags read (07#7.1), with the slow thresholds in use
// (adaptive or fixed, 07#7.4).
type FlagThresholds struct {
	LateAfter, StartAfter time.Duration
	OverExpectedFactor    float64
	RetriedAfter          int64
	Aging                 map[Status]Aging
}

// FlagFacts are what a task's flags are computed from: the task, its attempts by number (the open
// one's lease state read at the clock, Held for a held holder, C-18) and the tasks it depends on.
type FlagFacts struct {
	Task         Task
	Attempts     []Attempt
	Held         bool
	Dependencies []Task
}

// Flags computes the task's flags at now (02#15, 07#7). A closed task has none; a task in
// needs_owner never carries lease_expired, heartbeat_late or not_started (CL-7).
func Flags(f FlagFacts, th FlagThresholds, now time.Time) FlagSet {
	t := f.Task
	var out []Flag
	if t.Status != StatusDone && t.Status != StatusDropped {
		if t.Status != StatusNeedsOwner {
			out = append(out, leaseFlags(f, th, now)...)
		}
		out = append(out, statusFlags(f, th, now)...)
		out = append(out, agingFlag(f, th, now)...)
	}
	slices.SortStableFunc(out, func(a, b Flag) int { return levelRank(b.Level) - levelRank(a.Level) })
	return FlagSet{Flags: out, Attention: AttentionOf(out)}
}

// AttentionOf is stuck if any flag is, else slow if any is, else none (02#15).
func AttentionOf(flags []Flag) Attention {
	a := AttentionNone
	for _, f := range flags {
		if levelRank(f.Level) > levelRank(a) {
			a = f.Level
		}
	}
	return a
}

func levelRank(a Attention) int {
	return map[Attention]int{AttentionSlow: 1, AttentionStuck: 2}[a]
}

func openAttempt(as []Attempt) *Attempt {
	for i := range as {
		if as[i].Open() {
			return &as[i]
		}
	}
	return nil
}

// leaseFlags are lease_expired, heartbeat_late and not_started.
func leaseFlags(f FlagFacts, th FlagThresholds, now time.Time) []Flag {
	out := heldLeaseFlags(f, openAttempt(f.Attempts), th.LateAfter, now)
	t := f.Task
	if t.Status == StatusClaimed && th.StartAfter > 0 && now.Sub(t.StatusChangedAt) >= th.StartAfter {
		out = append(out, Flag{FlagNotStarted, AttentionSlow, t.StatusChangedAt.Add(th.StartAfter), "claimed " + Span(now.Sub(t.StatusChangedAt)) + " ago and not started"})
	}
	return out
}

// heldLeaseFlags are lease_expired and heartbeat_late of the open attempt a (none when nil); a
// held holder's late lease reads live (C-18).
func heldLeaseFlags(f FlagFacts, a *Attempt, lateAfter time.Duration, now time.Time) []Flag {
	if a == nil {
		return nil
	}
	switch state, last := a.LeaseStateAt(now, lateAfter), a.ClaimedAt; {
	case state == LeaseExpired:
		return []Flag{{FlagLeaseExpired, AttentionStuck, *a.LeaseExpiresAt, "lease ran out " + Span(now.Sub(*a.LeaseExpiresAt)) + " ago"}}
	case state == LeaseLate && !f.Held:
		if a.LastHeartbeatAt != nil {
			last = *a.LastHeartbeatAt
		}
		return []Flag{{FlagHeartbeatLate, AttentionStuck, last.Add(lateAfter), "no heartbeat for " + Span(now.Sub(last))}}
	}
	return nil
}

// statusFlags are the flags read from the task's own record and its relations.
func statusFlags(f FlagFacts, th FlagThresholds, now time.Time) []Flag {
	t, out := f.Task, []Flag{}
	if t.Status == StatusBlocked && t.StatusReason != nil && *t.StatusReason == ReasonAttemptsExhausted {
		out = append(out, Flag{FlagAttemptsExhausted, AttentionStuck, t.StatusChangedAt, "blocked: every attempt ran out of lease"})
	}
	for _, d := range f.Dependencies {
		if d.Status == StatusDropped {
			out = append(out, Flag{FlagDependencyDropped, AttentionStuck, closedOr(d), "depends on " + d.Key + ", which was dropped"})
			break
		}
	}
	out = append(out, attemptFlags(f, th, now)...)
	if th.RetriedAfter > 0 && t.AttemptCount >= th.RetriedAfter {
		since := t.StatusChangedAt
		if int(th.RetriedAfter) <= len(f.Attempts) {
			since = f.Attempts[th.RetriedAfter-1].ClaimedAt
		}
		out = append(out, Flag{FlagRetried, AttentionSlow, since, fmt.Sprintf("%d attempts so far", t.AttemptCount)})
	}
	if t.DueAt != nil && now.After(*t.DueAt) {
		out = append(out, Flag{FlagOverdue, AttentionSlow, *t.DueAt, "overdue by " + Span(now.Sub(*t.DueAt))})
	}
	return out
}

// attemptFlags are stale_calls and over_expected, read from the task's attempts.
func attemptFlags(f FlagFacts, th FlagThresholds, now time.Time) []Flag {
	t, out := f.Task, []Flag(nil)
	if last := lastEnded(f.Attempts); last != nil && last.StaleCallCount > 0 {
		out = append(out, Flag{
			FlagStaleCalls, AttentionStuck, *last.StaleCallAt,
			fmt.Sprintf("a worker that lost the task is still calling (%d refused)", last.StaleCallCount),
		})
	}
	if a := openAttempt(f.Attempts); t.Status == StatusInProgress && a != nil && a.StartedAt != nil && t.ExpectedMinutes != nil {
		minutes := min(*t.ExpectedMinutes, ExpectedMinutesMax) // one stored before the bound may be over it
		limit := time.Duration(float64(minutes) * th.OverExpectedFactor * float64(time.Minute))
		if wall := now.Sub(*a.StartedAt); wall > limit {
			out = append(out, Flag{
				FlagOverExpected, AttentionSlow, a.StartedAt.Add(limit),
				fmt.Sprintf("running %s, expected %d min", Span(wall), *t.ExpectedMinutes),
			})
		}
	}
	return out
}

func closedOr(t Task) time.Time {
	if t.ClosedAt != nil {
		return *t.ClosedAt
	}
	return t.StatusChangedAt
}

// lastEnded is the attempt that ended last, by number.
func lastEnded(as []Attempt) *Attempt {
	var out *Attempt
	for i := range as {
		if !as[i].Open() && (out == nil || as[i].Number > out.Number) {
			out = &as[i]
		}
	}
	return out
}

// agingFlag is aging (07#7.3): age in status, or for blocked its quiet time (DV-04), past the
// status's slow or stuck threshold.
func agingFlag(f FlagFacts, th FlagThresholds, now time.Time) []Flag {
	t := f.Task
	limits, ok := th.Aging[t.Status]
	if !ok {
		return nil
	}
	start, what := t.StatusChangedAt, StatusWords(t.Status)+" "
	if t.Status == StatusBlocked {
		start = latest(start, t.LastActivityAt)
		for _, d := range f.Dependencies {
			start = latest(start, d.LastActivityAt)
		}
		what = "blocked, nothing changed for "
	}
	age := now.Sub(start)
	switch {
	case limits.Stuck > 0 && age >= limits.Stuck:
		return []Flag{{FlagAging, AttentionStuck, start.Add(limits.Stuck), what + Span(age) + ", stuck after " + Span(limits.Stuck)}}
	case limits.Slow > 0 && age >= limits.Slow:
		msg := what + Span(age) + ", slow after " + Span(limits.Slow)
		if limits.DefaultSlow {
			msg += " (default threshold)"
		}
		return []Flag{{FlagAging, AttentionSlow, start.Add(limits.Slow), msg}}
	}
	return nil
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// StatusWords is a status as a sentence says it: in_progress is "in progress".
func StatusWords(s Status) string { return strings.ReplaceAll(string(s), "_", " ") }

// Span is a duration in words, rounded down: "under 1 min", "95 min", "3 h", "2 d".
func Span(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under 1 min"
	case d < 2*time.Hour:
		return fmt.Sprintf("%d min", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d/time.Hour))
	}
	return fmt.Sprintf("%d d", int(d/(24*time.Hour)))
}
