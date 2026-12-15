package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// The operations of the queue and an attempt that W4-01 builds (02#16.2), by their catalogue names.
const (
	OpQueueClaim       = "queue.claim"
	OpQueuePeek        = "queue.peek"
	OpAttemptStart     = "attempt.start"
	OpAttemptHeartbeat = "attempt.heartbeat"
	OpAttemptRelease   = "attempt.release"
	OpAttemptNudge     = "attempt.nudge"
	OpLeaseSweep       = "lease.sweep"
)

// AttemptState is an attempt's place in its life (02#5, attempt_state).
type AttemptState string

// The attempt states.
const (
	AttemptClaimed AttemptState = "claimed"
	AttemptRunning AttemptState = "running"
	AttemptWaiting AttemptState = "waiting"
	AttemptEnded   AttemptState = "ended"
)

// AttemptOutcome is how an attempt ended (02#5, attempt_outcome).
type AttemptOutcome string

// The attempt outcomes.
const (
	OutcomeDone      AttemptOutcome = "done"
	OutcomePartial   AttemptOutcome = "partial"
	OutcomeBlocked   AttemptOutcome = "blocked"
	OutcomeFailed    AttemptOutcome = "failed"
	OutcomeReleased  AttemptOutcome = "released"
	OutcomeExpired   AttemptOutcome = "expired"
	OutcomeCancelled AttemptOutcome = "cancelled"
)

// LeaseState is an attempt's lease as the clock reads it (02#15): never stored (CL-8).
type LeaseState string

// The lease states.
const (
	LeaseLive    LeaseState = "live"
	LeaseLate    LeaseState = "late"
	LeaseExpired LeaseState = "expired"
	LeaseStopped LeaseState = "stopped"
	LeaseNone    LeaseState = "none"
)

// Attempt is one consumer's try at a task (02#10.1): created by a claim, holding the lease while
// it is open. The result fields (10.2) come with attempt.finish; usage (10.3) with W4-11. A
// nullable field is a pointer.
type Attempt struct {
	ID                 uuid.UUID
	TaskID             uuid.UUID
	Number             int64
	State              AttemptState
	Outcome            *AttemptOutcome
	ClaimedBy          uuid.UUID
	Holder             uuid.UUID
	WorkerLabel        *string
	SessionRef         *string
	AgentKind          *string
	Model              *string
	Lane               string
	TaskLane           string
	TaskVersionAtClaim int64
	ContractSnapshot   json.RawMessage
	ClaimedAt          time.Time
	StartedAt          *time.Time
	LeaseExpiresAt     *time.Time
	LastHeartbeatAt    *time.Time
	HeartbeatCount     int64
	ProgressNote       *string
	ProgressAt         *time.Time
	NudgeCount         int64
	LastNudgeAt        *time.Time
	NotifiedSeq        int64
	EndedAt            *time.Time
	EndedBy            *uuid.UUID
	EndNote            *string
	StaleCallAt        *time.Time
	StaleCallCount     int64
	Result
	Usage
}

// Open reports whether the attempt has not ended (CL-13: a task has at most one open attempt).
func (a *Attempt) Open() bool { return a.State != AttemptEnded }

// IsActor reports whether actor is one of the attempt's actors: its holder or who claimed it (CL-5).
func (a *Attempt) IsActor(actor uuid.UUID) bool { return actor == a.Holder || actor == a.ClaimedBy }

// LeaseStateAt is the lease as the clock reads it at now (02#15): late once the last heartbeat (or
// the claim) is lateAfter old, expired once the lease has run out, whether or not the sweep has
// ended the attempt yet.
func (a *Attempt) LeaseStateAt(now time.Time, lateAfter time.Duration) LeaseState {
	switch {
	case a.State == AttemptEnded:
		return LeaseNone
	case a.State == AttemptWaiting:
		return LeaseStopped
	case a.LeaseExpiresAt != nil && !now.Before(*a.LeaseExpiresAt):
		return LeaseExpired
	}
	last := a.ClaimedAt
	if a.LastHeartbeatAt != nil {
		last = *a.LastHeartbeatAt
	}
	if now.Sub(last) >= lateAfter {
		return LeaseLate
	}
	return LeaseLive
}

// Renew moves the lease to now plus lease and records the heartbeat (CL-6). CL-14: only Ergon's
// clock counts.
func (a *Attempt) Renew(now time.Time, lease time.Duration) {
	now = StorageTime(now)
	expires := now.Add(lease)
	a.LeaseExpiresAt, a.LastHeartbeatAt = &expires, &now
	a.HeartbeatCount++
}

// Finish writes the result an attempt's actors hand in and ends it with their outcome (C-09
// criterion 1): the reason is its end note (08#7.2 REASON).
func (a *Attempt) Finish(outcome AttemptOutcome, r Result, by uuid.UUID, reason *string, now time.Time) {
	a.Result = r
	a.End(outcome, by, reason, now)
}

// End closes the attempt with an outcome, by an actor, with the reason given (02#10.1); an ended
// attempt has no lease (I-17).
func (a *Attempt) End(outcome AttemptOutcome, by uuid.UUID, note *string, now time.Time) {
	now = StorageTime(now)
	a.State, a.Outcome, a.EndedAt, a.EndedBy, a.EndNote, a.LeaseExpiresAt = AttemptEnded, &outcome, &now, &by, note, nil
}

// Nudge records a probe or a nudge a dispatcher sent a silent holder (CL-12): both count, and the
// lease is not touched.
func (a *Attempt) Nudge(now time.Time) {
	a.NudgeCount++
	a.LastNudgeAt = new(StorageTime(now))
}

// Revivable is rule CL-10: an attempt that ended expired, is still the task's latest, and whose
// task has not moved since the sweep ended it, may be reopened by its actors.
func (a *Attempt) Revivable(t *Task) bool {
	return a.State == AttemptEnded && a.Outcome != nil && *a.Outcome == OutcomeExpired &&
		t.CurrentAttemptID == nil && t.AttemptCount == a.Number && a.EndedAt != nil &&
		t.StatusChangedAt.Equal(*a.EndedAt) && t.StatusReason != nil &&
		(*t.StatusReason == ReasonLeaseExpired || *t.StatusReason == ReasonAttemptsExhausted)
}

// Revive reopens an expired attempt (CL-10): its outcome cleared, running again if it had started,
// with a fresh lease from now.
func (a *Attempt) Revive(now time.Time, lease time.Duration) {
	a.State = AttemptClaimed
	if a.StartedAt != nil {
		a.State = AttemptRunning
	}
	a.Outcome, a.EndedAt, a.EndedBy, a.EndNote = nil, nil, nil, nil
	a.Renew(now, lease)
}

// AttemptEndedError is CL-9's refusal of a call for an ended attempt: how it ended, by whom, when,
// why, and who holds the task now (by the handles the caller fills in).
func AttemptEndedError(a *Attempt, endedBy, currentHolder string) error {
	r := &RefusalError{
		Code: CodeAttemptEnded, Detail: "the attempt is over: this task is no longer yours",
		EndedBy: endedBy, CurrentHolder: currentHolder, EndNote: a.EndNote, EndedAt: a.EndedAt,
	}
	if a.Outcome != nil {
		r.Outcome = string(*a.Outcome)
	}
	return r
}

// TaskHeldError is F-1's and CL-3's refusal of a task someone else holds: who, which attempt and
// until when.
func TaskHeldError(detail, holder string, a *Attempt) error {
	return &RefusalError{
		Code: CodeTaskHeld, Detail: detail, Holder: holder, Attempt: a.ID.String(), LeaseExpiresAt: a.LeaseExpiresAt,
	}
}

// StaleCallChanges is what the attempt.stale_call event records (CL-9): the count of refused calls
// and when the first came.
func StaleCallChanges(before, after *Attempt) []Change {
	values := func(a *Attempt) row {
		return row{
			names:  []string{"stale_call_count", "stale_call_at"},
			values: map[string]any{"stale_call_count": a.StaleCallCount, "stale_call_at": optional(a.StaleCallAt)},
		}
	}
	was := values(before)
	return rowChanges(&was, values(after))
}

// NudgeChanges is what a nudge's event records (CL-12): the count and when.
func NudgeChanges(before, after *Attempt) []Change {
	values := func(a *Attempt) row {
		return row{
			names:  []string{"nudge_count", "last_nudge_at"},
			values: map[string]any{"nudge_count": a.NudgeCount, "last_nudge_at": optional(a.LastNudgeAt)},
		}
	}
	was := values(before)
	return rowChanges(&was, values(after))
}

// AttemptChanges is what an event about an attempt alone records (E-5: a heartbeat with a progress
// note): the progress note and when it came.
func AttemptChanges(before, after *Attempt) []Change {
	values := func(a *Attempt) row {
		return row{
			names:  []string{"progress_note", "progress_at"},
			values: map[string]any{"progress_note": optional(a.ProgressNote), "progress_at": optional(a.ProgressAt)},
		}
	}
	was := values(before)
	return rowChanges(&was, values(after))
}
