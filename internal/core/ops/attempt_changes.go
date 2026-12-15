package ops

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttemptStaleCall is the one event action that is not an operation: a call refused because its
// attempt had ended, recorded the first time (CL-9, S-28 criterion 2).
const OpAttemptStaleCall = "attempt.stale_call"

// Notice is one thing someone other than the attempt's actors did to its task since the holder was
// last told (CL-6, 04#5): the event's seq, time, action and actor, a line saying what it was, and
// the fields it changed.
type Notice struct {
	Seq        int64     `json:"seq"`
	OccurredAt time.Time `json:"occurred_at"`
	Action     string    `json:"action"`
	Actor      string    `json:"actor"`
	Summary    string    `json:"summary"`
	Fields     []string  `json:"fields"`
}

// noticeMax is the most notices one answer carries; the rest come with the next call (W4-08b).
const noticeMax = 50

// allSeqs is an EventQuery's Through when every seq is wanted.
const allSeqs = int64(1) << 62

// notices reads what others did to a's task after a.NotifiedSeq, oldest first, and moves
// NotifiedSeq to the last event read (CL-6). It reports whether NotifiedSeq moved; the caller
// writes the attempt. Events by the attempt's own actors are passed over, not told.
func (c *Core) notices(ctx context.Context, a *domain.Attempt) ([]Notice, bool, error) {
	events, err := c.ports.Events.Events(ctx, EventQuery{After: a.NotifiedSeq, Through: allSeqs, Limit: noticeMax, TaskID: &a.TaskID})
	if err != nil || len(events) == 0 {
		return []Notice{}, false, err
	}
	out := []Notice{}
	for _, e := range events {
		if a.IsActor(e.Actor) {
			continue
		}
		n := Notice{Seq: e.Seq, OccurredAt: e.OccurredAt, Action: e.Action, Actor: c.handleOf(ctx, e.Actor), Fields: []string{}}
		for _, ch := range e.Changes {
			n.Fields = append(n.Fields, ch.Field)
		}
		n.Summary = n.Actor + " did " + e.Action
		if e.Reason != nil {
			n.Summary += ": " + *e.Reason
		}
		out = append(out, n)
	}
	a.NotifiedSeq = events[len(events)-1].Seq
	return out, true, nil
}

// moveDone is a decided task move as it is written: the operation, the task before and after, the
// reason, and whether the move may take the task from its holder (F-1).
type moveDone struct {
	op            string
	before, after *domain.Task
	reason        *string
	takes         bool
}

// finishMove ends the attempt a move took the task from (takeBack), writes the task with its version
// up by one, and returns the move's one event: about the task, carrying the ended attempt.
func (c *Core) finishMove(ctx context.Context, by uuid.UUID, d moveDone, now time.Time) (*domain.Event, error) {
	var ended *uuid.UUID
	if d.takes {
		var err error
		if ended, err = c.takeBack(ctx, by, d, now); err != nil {
			return nil, err
		}
	}
	t := d.after
	t.Version, t.UpdatedAt, t.LastActivityAt = d.before.Version+1, now, now
	if err := c.ports.Tasks.UpdateTask(ctx, *t); err != nil {
		return nil, err
	}
	from, to := d.before.Status, t.Status
	return &domain.Event{
		Action: d.op, Entity: domain.EntityTask, EntityID: t.ID, Changes: domain.TaskChanges(d.before, t),
		FromStatus: &from, ToStatus: &to, Reason: d.reason, AttemptID: ended,
	}, nil
}

// takeBack ends the open attempt that a move takes the task from (F-1, DM-16): outcome cancelled,
// ended by the caller with the move's reason. It returns the attempt's id, or nil when the task was
// not held.
func (c *Core) takeBack(ctx context.Context, by uuid.UUID, d moveDone, now time.Time) (*uuid.UUID, error) {
	if d.before.CurrentAttemptID == nil || d.after.Status == domain.StatusClaimed || d.after.Status == domain.StatusInProgress {
		return nil, nil //nolint:nilnil // nobody held the task, or still does: no attempt ends
	}
	a, err := c.ports.Attempts.Attempt(ctx, *d.before.CurrentAttemptID)
	if err != nil {
		return nil, err
	}
	d.after.CurrentAttemptID = nil
	if !a.Open() {
		return nil, nil //nolint:nilnil // already over (an expired lease the sweep has not reached)
	}
	a.End(domain.OutcomeCancelled, by, d.reason, now)
	return &a.ID, c.ports.Attempts.UpdateAttempt(ctx, a)
}

// forced sets on m what F-1 reads: force as the caller sent it, and whether the caller is one of the
// actors of t's open attempt (the holder moving its own task needs no force).
func (c *Core) forced(ctx context.Context, caller domain.Caller, t *domain.Task, m *domain.Move, force bool) error {
	m.Force = force
	if t.CurrentAttemptID == nil {
		return nil
	}
	a, err := c.ports.Attempts.Attempt(ctx, *t.CurrentAttemptID)
	m.ByHolder = err == nil && a.Open() && a.IsActor(caller.ActorID)
	return err
}

// staleCall records a call refused attempt_ended (CL-9, S-28 criterion 2), in a unit of its own
// after the refused one rolled back: the attempt counts it, and the first is an attempt.stale_call
// event on the task. Only the attempt's own actors' calls count; a replayed refusal is not a call.
func (c *Core) staleCall(ctx context.Context, caller domain.Caller, ref string) error {
	id, err := uuid.Parse(ref)
	if err != nil {
		return nil //nolint:nilerr // validated before any attempt_ended
	}
	var signals []Signal
	err = c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		signals = nil
		a, rerr := c.ports.Attempts.Attempt(ctx, id)
		if rerr != nil {
			return rerr
		}
		t, rerr := c.ports.Tasks.TaskForUpdate(ctx, a.TaskID)
		if rerr == nil {
			a, rerr = c.ports.Attempts.Attempt(ctx, id)
		}
		if rerr != nil || a.Open() || !a.IsActor(caller.ActorID) {
			return rerr
		}
		now := c.now()
		before := a
		a.StaleCallCount++
		if a.StaleCallAt == nil {
			a.StaleCallAt = new(domain.StorageTime(now))
		}
		if rerr = c.ports.Attempts.UpdateAttempt(ctx, a); rerr != nil || before.StaleCallAt != nil {
			return rerr
		}
		e := &domain.Event{
			Action: OpAttemptStaleCall, Entity: domain.EntityAttempt, EntityID: a.ID, AttemptID: &a.ID,
			Changes: domain.StaleCallChanges(&before, &a),
		}
		signals, rerr = c.record(ctx, caller, []effect{{event: e, task: &t}}, now)
		return rerr
	})
	if err == nil && len(signals) > 0 {
		c.ports.Signals.Committed(ctx, signals)
	}
	return err
}

// isAttemptEnded reports whether err is CL-9's refusal.
func isAttemptEnded(err error) bool {
	r, ok := domain.RefusalOf(err)
	return ok && r.Code == domain.CodeAttemptEnded
}
