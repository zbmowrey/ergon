package ops

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// An attempt's operations (02#16.2): the attempt's actors start it (T-06), keep its lease alive
// (CL-6, reviving an expired one, CL-10) and give the task back (T-07).
const (
	OpAttemptStart     = domain.OpAttemptStart
	OpAttemptHeartbeat = domain.OpAttemptHeartbeat
	OpAttemptRelease   = domain.OpAttemptRelease
)

// AttemptCall is what attempt.start and attempt.heartbeat take: the attempt by id; start's session
// fields; heartbeat's progress note (at most 500 characters).
type AttemptCall struct {
	Attempt      string  `json:"attempt"`
	WorkerLabel  *string `json:"worker_label,omitempty"`
	SessionRef   *string `json:"session_ref,omitempty"`
	Model        *string `json:"model,omitempty"`
	ProgressNote *string `json:"progress_note,omitempty"`
	Reason       *string `json:"reason,omitempty"`
}

// AttemptRelease is what attempt.release takes: the attempt, the reason (required, T-07) and force,
// which lets a Producer take back a task another holds (F-1).
type AttemptRelease struct {
	Attempt string  `json:"attempt"`
	Reason  *string `json:"reason,omitempty"`
	Force   bool    `json:"force,omitempty"`
}

// AttemptAnswer is an attempt operation's answer (04#6.1): the attempt, its task, the lease (nil
// once the attempt is waiting or ended), whether the call revived it (CL-10) and the notices of what
// others did to the task since the holder was last told (CL-6, C-14).
type AttemptAnswer struct {
	Attempt AttemptView  `json:"attempt"`
	Task    *domain.Task `json:"task"`
	Lease   *LeaseTerms  `json:"lease,omitempty"`
	Revived bool         `json:"revived,omitempty"`
	Notices []Notice     `json:"notices"`
}

// StartAttempt is attempt.start (T-06): a claimed task goes to in_progress and its attempt runs, with
// a fresh lease. Starting a running attempt again changes nothing (E-2).
func (c *Core) StartAttempt(ctx context.Context, caller domain.Caller, in AttemptCall) (AttemptAnswer, error) {
	return attemptWrite(ctx, c, caller, attemptOp[AttemptCall]{
		op: OpAttemptStart, graph: true, in: in, ref: in.Attempt, validate: checkAttemptCall,
		body: func(ctx context.Context, h *held, now time.Time) ([]effect, error) {
			if h.attempt.State != domain.AttemptClaimed {
				return nil, nil
			}
			h.attempt.State, h.attempt.StartedAt = domain.AttemptRunning, new(domain.StorageTime(now))
			for _, s := range []struct {
				body   *string
				header string
				field  **string
			}{{in.WorkerLabel, caller.WorkerLabel, &h.attempt.WorkerLabel}, {in.SessionRef, caller.SessionRef, &h.attempt.SessionRef}, {in.Model, "", &h.attempt.Model}} {
				if v := sessionValue(s.body, s.header); v != nil {
					*s.field = v
				}
			}
			h.attempt.Renew(now, h.terms.lease)
			return h.move(ctx, c, domain.Move{Op: OpAttemptStart, Note: in.Reason, ByHolder: true}, now)
		},
	})
}

// Heartbeat is attempt.heartbeat (CL-6): the lease moves to now plus its length. It writes an event
// only for a progress note (E-5) or a revival (CL-10, T-10).
func (c *Core) Heartbeat(ctx context.Context, caller domain.Caller, in AttemptCall) (AttemptAnswer, error) {
	return attemptWrite(ctx, c, caller, attemptOp[AttemptCall]{
		op: OpAttemptHeartbeat, in: in, ref: in.Attempt, validate: checkAttemptCall,
		body: func(ctx context.Context, h *held, now time.Time) ([]effect, error) {
			before := h.attempt
			if h.attempt.State == domain.AttemptWaiting {
				return nil, nil // CL-7: no lease to keep
			}
			if in.ProgressNote != nil {
				h.attempt.ProgressNote, h.attempt.ProgressAt = in.ProgressNote, new(domain.StorageTime(now))
			}
			if h.revive {
				h.attempt.Revive(now, h.terms.lease)
				return h.move(ctx, c, domain.Move{Op: OpAttemptHeartbeat, Note: in.Reason, Started: h.attempt.StartedAt != nil}, now)
			}
			wasLate := h.attempt.LeaseStateAt(now, h.terms.lateAfter) == domain.LeaseLate
			h.attempt.Renew(now, h.terms.lease)
			if err := c.ports.Attempts.UpdateAttempt(ctx, h.attempt); err != nil {
				return nil, err
			}
			if in.ProgressNote == nil {
				if wasLate { // 06#4.3: the one beat, late to live, with no event
					return []effect{{beat: &h.task}}, nil
				}
				return nil, nil
			}
			e := &domain.Event{
				Action: OpAttemptHeartbeat, Entity: domain.EntityAttempt, EntityID: h.attempt.ID, AttemptID: &h.attempt.ID,
				Changes: domain.AttemptChanges(&before, &h.attempt), Reason: in.Reason,
			}
			return []effect{{event: e, task: &h.task}}, nil
		},
	})
}

// ReleaseAttempt is attempt.release (T-07, CL-11): the task is ready again in its old place (OR-4).
// The attempt's actors release it (outcome released); a Producer only with force (outcome
// cancelled, F-1).
func (c *Core) ReleaseAttempt(ctx context.Context, caller domain.Caller, in AttemptRelease) (AttemptAnswer, error) {
	call := AttemptCall{Attempt: in.Attempt}
	return attemptWrite(ctx, c, caller, attemptOp[AttemptRelease]{
		op: OpAttemptRelease, in: in, ref: in.Attempt,
		validate: func(AttemptRelease) error { return errors.Join(checkAttemptCall(call), checkRelease(in)) },
		body: func(ctx context.Context, h *held, now time.Time) ([]effect, error) {
			if h.attempt.State == domain.AttemptWaiting {
				return h.releaseWaiting(ctx, c, in, caller.ActorID, now)
			}
			outcome := domain.OutcomeReleased
			if !h.byActor {
				outcome = domain.OutcomeCancelled
			}
			effects, err := h.move(ctx, c, domain.Move{Op: OpAttemptRelease, Note: in.Reason, ByHolder: h.byActor, Force: in.Force}, now)
			if err != nil {
				return nil, err
			}
			h.attempt.End(outcome, caller.ActorID, in.Reason, now)
			return effects, c.ports.Attempts.UpdateAttempt(ctx, h.attempt)
		},
	})
}

func checkRelease(in AttemptRelease) error {
	if in.Reason == nil {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the release is not valid", Fields: []domain.FieldProblem{
			{Field: argReason, Code: domain.FieldRequired, Problem: "is required: why the task goes back (T-07)"},
		}}
	}
	return domain.CheckReason(in.Reason)
}

func checkAttemptCall(in AttemptCall) error {
	var p []domain.FieldProblem
	if _, err := uuid.Parse(in.Attempt); err != nil {
		p = append(p, domain.FieldProblem{Field: "attempt", Code: domain.FieldMalformed, Problem: "must be an attempt's id"})
	}
	if in.ProgressNote != nil && (len([]rune(*in.ProgressNote)) > domain.LineMax || *in.ProgressNote == "") {
		p = append(p, domain.FieldProblem{Field: "progress_note", Code: domain.FieldTooLong, Problem: "must be 1 to 500 characters", Max: domain.LineMax})
	}
	if len(p) == 0 {
		return checkClaim(QueueClaim{Lane: new(""), WorkerLabel: in.WorkerLabel, SessionRef: in.SessionRef, Model: in.Model, Reason: in.Reason})
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the call is not valid", Fields: p}
}

// held is an attempt operation's rows, locked: the task, the attempt, the lease terms of its lane,
// whether the caller is one of the attempt's actors and whether the call revives it (CL-10).
type held struct {
	task    domain.Task
	attempt domain.Attempt
	terms   leaseTerms
	byActor bool
	revive  bool
	before  domain.Task
}

// move takes the task through the table by m, writes it and the attempt, and returns its event.
func (h *held) move(ctx context.Context, c *Core, m domain.Move, now time.Time) ([]effect, error) {
	step, err := domain.Transit(&h.task, m)
	if err != nil {
		return nil, err
	}
	domain.ApplyStep(&h.task, step, now)
	h.task.CurrentAttemptID = nil
	if step.To == domain.StatusClaimed || step.To == domain.StatusInProgress {
		h.task.CurrentAttemptID = &h.attempt.ID
	}
	h.task.Version, h.task.UpdatedAt, h.task.LastActivityAt = h.before.Version+1, now, now
	if err := c.ports.Tasks.UpdateTask(ctx, h.task); err != nil {
		return nil, err
	}
	if err := c.ports.Attempts.UpdateAttempt(ctx, h.attempt); err != nil {
		return nil, err
	}
	return []effect{{event: attemptEvent(m.Op, &h.before, &h.task, h.attempt.ID, m.Note), task: &h.task}}, nil
}

// attemptOp is one attempt operation: its name, input, the attempt it names, its validation and its
// body once the attempt is held.
type attemptOp[I any] struct {
	op       string
	in       I
	ref      string
	validate func(I) error
	body     func(context.Context, *held, time.Time) ([]effect, error)
	graph    bool // under the graph lock: it may close the task (PC-4) or bring it back to a holder (PC-2)
}

// errUnderGraph ends a heartbeat's unit that found an attempt to revive without the graph lock. Only
// the rows show that it is needed, and it comes before them (01#7.3), so the unit runs again under it.
var errUnderGraph = errors.New("the revival needs the graph lock")

// attemptWrite runs an attempt operation through the pipeline: the attempt and its task locked,
// the caller one of its actors (or a Producer, for release with force), an ended attempt refused
// attempt_ended unless a heartbeat or a finish revives it (CL-9, CL-10), then body; the answer
// carries the holder's notices (CL-6). A heartbeat that revives runs a second time, under the graph
// lock. A refusal attempt_ended that was not a replay is then recorded (CL-9).
func attemptWrite[I any](ctx context.Context, c *Core, caller domain.Caller, w attemptOp[I]) (AttemptAnswer, error) {
	replay := false
	if caller.Replayed == nil {
		caller.Replayed = &replay
	}
	ans, err := attemptUnit(ctx, c, caller, w)
	if errors.Is(err, errUnderGraph) {
		w.graph = true
		ans, err = attemptUnit(ctx, c, caller, w)
	}
	if isAttemptEnded(err) && !*caller.Replayed {
		if serr := c.staleCall(ctx, caller, w.ref); serr != nil {
			return ans, serr
		}
	}
	return ans, err
}

func attemptUnit[I any](ctx context.Context, c *Core, caller domain.Caller, w attemptOp[I]) (AttemptAnswer, error) {
	return write(ctx, c, caller, writeOp[I, AttemptAnswer]{
		op: w.op, in: w.in, validate: w.validate,
		body: underGraph(c, func(I) bool { return w.graph }, func(ctx context.Context, _ I, now time.Time) (AttemptAnswer, []effect, error) {
			h, err := c.holdAttempt(ctx, caller, w.op, w.ref, w.graph)
			if err != nil {
				return AttemptAnswer{}, nil, err
			}
			effects, err := w.body(ctx, h, now)
			if err != nil {
				return AttemptAnswer{}, nil, err
			}
			if h.task.Key, err = c.taskKey(ctx, h.task.Number); err != nil {
				return AttemptAnswer{}, nil, err
			}
			notices, moved, err := c.notices(ctx, &h.attempt)
			if err == nil && moved {
				err = c.ports.Attempts.UpdateAttempt(ctx, h.attempt)
			}
			if err != nil {
				return AttemptAnswer{}, nil, err
			}
			ans := AttemptAnswer{Attempt: c.attemptView(ctx, h.attempt, now, h.terms), Task: &h.task, Revived: h.revive, Notices: notices}
			if h.attempt.LeaseExpiresAt != nil {
				ans.Lease = h.terms.wire(h.attempt.LeaseExpiresAt)
			}
			return ans, effects, nil
		}),
	})
}

// holdAttempt reads and locks an attempt operation's rows and decides who may go on (CL-9); graph
// says the unit holds the graph lock.
func (c *Core) holdAttempt(ctx context.Context, caller domain.Caller, op, ref string, graph bool) (*held, error) {
	id := uuid.MustParse(ref) // validated
	a, err := c.ports.Attempts.Attempt(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityAttempt, Detail: "no attempt " + ref}
	}
	if err != nil {
		return nil, err
	}
	t, err := c.ports.Tasks.TaskForUpdate(ctx, a.TaskID)
	if err == nil {
		a, err = c.ports.Attempts.Attempt(ctx, id) // as it is under the task's lock
	}
	if err != nil {
		return nil, err
	}
	h := &held{task: t, attempt: a, before: t, byActor: a.IsActor(caller.ActorID)}
	if h.terms, err = c.leaseTerms(ctx, a.TaskLane); err != nil {
		return nil, err
	}
	if err = c.mayCall(ctx, caller, op, h.byActor); err != nil {
		return nil, err
	}
	if err = c.mayStart(h, op); err != nil {
		return nil, err
	}
	if a.Open() && a.State == domain.AttemptClaimed && (op == OpAttemptStart || op == OpAttemptFinish) {
		if err := c.checkFirstStart(ctx, &t, graph); err != nil {
			return nil, err
		}
	}
	if a.Open() || op == OpAttemptRecordUsage { // usage is recorded after the finish too (C-19)
		return h, nil
	}
	if h.revive, err = c.revives(ctx, h, op, graph); err != nil {
		return nil, err
	}
	if !h.revive {
		return nil, c.attemptEnded(ctx, &a, &t)
	}
	if a.StartedAt == nil {
		if err := c.checkFirstStart(ctx, &t, graph); err != nil {
			return nil, err
		}
	}
	return h, nil
}

// Retry the unit under the graph lock before reading edges (CL-10).
func (c *Core) checkFirstStart(ctx context.Context, t *domain.Task, graph bool) error {
	if !graph {
		return errUnderGraph
	}
	statuses, err := c.dependencyStatuses(ctx, t)
	if err != nil {
		return err
	}
	if reasons := domain.DependencyBlockers(statuses); len(reasons) > 0 {
		return domain.NotEligibleError(reasons)
	}
	return nil
}

// revives says whether op reopens the ended attempt h holds (CL-10). A heartbeat does not when the
// task became a parent since: that is worked through its children (PC-2). A finish still hands its
// result in; it closes no task over an open child (PC-4).
func (c *Core) revives(ctx context.Context, h *held, op string, graph bool) (bool, error) {
	switch {
	case op != OpAttemptHeartbeat && op != OpAttemptFinish, !h.byActor, !h.attempt.Revivable(&h.task), c.unapproved(&h.task):
		return false, nil
	case op == OpAttemptFinish:
		return true, nil
	case !graph:
		return false, errUnderGraph
	case h.task.Type == domain.TypeGroup:
		return false, nil
	}
	child, err := c.hasChild(ctx, h.task.ID, domain.DeletedInclude) // as for a pull: it can be restored
	return !child, err
}

// unapproved reports whether t may not be worked on yet: with passkeys on, it waits for the owner's
// approval (02#11.1, PK-5).
func (c *Core) unapproved(t *domain.Task) bool {
	return c.ports.PasskeyRequired && domain.ApprovalPending(t)
}

// mayStart refuses to start a claimed attempt on an unapproved task; a finish would start it too (T-06).
func (c *Core) mayStart(h *held, op string) error {
	starts := op == OpAttemptStart || (op == OpAttemptFinish && h.attempt.State == domain.AttemptClaimed)
	if starts && c.unapproved(&h.task) {
		return domain.NotEligibleError([]string{domain.NotEligibleApproval})
	}
	return nil
}

// mayCall is CL-9's who: an attempt's actors; release and record_usage also let a Producer in (F-1, C-19).
func (c *Core) mayCall(ctx context.Context, caller domain.Caller, op string, byActor bool) error {
	switch {
	case byActor:
		return nil
	case op != OpAttemptRelease && op != OpAttemptRecordUsage:
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: op + " is for the attempt's holder or who claimed it"}
	}
	return c.mayForce(ctx, caller, op)
}

// mayForce is F-1's caller: someone who is not the attempt's actor needs produce to take a task back.
func (c *Core) mayForce(ctx context.Context, caller domain.Caller, op string) error {
	produce, err := c.may(ctx, caller, domain.CapProduce)
	if err != nil {
		return err
	}
	if !produce {
		detail := "taking back a task someone else holds needs the produce capability"
		if op == OpAttemptRecordUsage {
			detail = "recording usage on an attempt someone else holds needs the produce capability"
		}
		return &domain.RefusalError{Code: domain.CodeForbidden, Capability: domain.CapProduce, Detail: detail}
	}
	return nil
}

// attemptEnded is CL-9's refusal, naming who holds the task now.
func (c *Core) attemptEnded(ctx context.Context, a *domain.Attempt, t *domain.Task) error {
	now := ""
	if t.CurrentAttemptID != nil {
		if cur, err := c.ports.Attempts.Attempt(ctx, *t.CurrentAttemptID); err == nil {
			now = c.handleOf(ctx, cur.Holder)
		}
	}
	by := ""
	if a.EndedBy != nil {
		by = c.handleOf(ctx, *a.EndedBy)
	}
	return domain.AttemptEndedError(a, by, now)
}

// attemptView is a as the surfaces show it at now.
func (c *Core) attemptView(ctx context.Context, a domain.Attempt, now time.Time, terms leaseTerms) AttemptView {
	v := AttemptView{
		Attempt: a, Holder: c.handleOf(ctx, a.Holder), ClaimedBy: c.handleOf(ctx, a.ClaimedBy),
		LeaseState: a.LeaseStateAt(now, terms.lateAfter), HeartbeatSeconds: int64(terms.heartbeat / time.Second),
	}
	if v.LeaseState == domain.LeaseLate && c.holderHeld(ctx, a.Holder) {
		v.LeaseState = domain.LeaseLive // C-18 criterion 2: the dispatcher keeps a borrowed worker's lease, so it is never listed as late
	}
	if a.EndedBy != nil {
		v.EndedBy = new(c.handleOf(ctx, *a.EndedBy))
	}
	return v
}

// holderHeld says whether the actor is held (C-18); one that cannot be read is not.
func (c *Core) holderHeld(ctx context.Context, id uuid.UUID) bool {
	a, err := c.ports.Actors.Actor(ctx, id)
	return err == nil && a.HeldAt != nil
}

// attemptEvent is the one event of a call that moves a task with its attempt (W4-01a): about the
// task, carrying the attempt.
func attemptEvent(op string, before, after *domain.Task, attempt uuid.UUID, reason *string) *domain.Event {
	from, to := before.Status, after.Status
	return &domain.Event{
		Action: op, Entity: domain.EntityTask, EntityID: after.ID, AttemptID: &attempt,
		Changes: domain.TaskChanges(before, after), FromStatus: &from, ToStatus: &to, Reason: reason,
	}
}

// leaseTerms are the lease settings of 02#18 for a lane: its own lease length, or the setting.
type leaseTerms struct {
	lease, heartbeat, lateAfter time.Duration
	maxExpired                  int64
}

func (t leaseTerms) wire(expires *time.Time) *LeaseTerms {
	return &LeaseTerms{ExpiresAt: expires, HeartbeatSeconds: int64(t.heartbeat / time.Second), LateAfterSeconds: int64(t.lateAfter / time.Second)}
}

func (c *Core) leaseTerms(ctx context.Context, lane string) (leaseTerms, error) {
	set, err := c.storedSettings(ctx)
	if err != nil {
		return leaseTerms{}, err
	}
	n := func(key string) int64 {
		def, _ := domain.SettingNamed(key)
		var v float64
		_ = json.Unmarshal(settingValue(def, set).Value, &v) // a stored setting passed CheckSetting
		return int64(def.Capped(v))
	}
	sec := func(key string) time.Duration { return time.Duration(n(key)) * time.Second }
	t := leaseTerms{
		lease: sec("lease.seconds"), heartbeat: sec("lease.heartbeat_seconds"), lateAfter: sec("lease.late_after_seconds"),
		maxExpired: n("lease.max_expired_attempts"),
	}
	lanes, err := c.ports.Lanes.Lanes(ctx)
	for _, l := range lanes {
		if l.Key == lane && l.LeaseSeconds != nil {
			t.lease = time.Duration(min(*l.LeaseSeconds, domain.LeaseSecondsMax)) * time.Second // one stored before the bound may be over it
		}
	}
	return t, err
}

func sessionValue(body *string, header string) *string {
	if body != nil {
		return body
	}
	return text(header)
}

func containsCap(caps []domain.Capability, c domain.Capability) bool {
	return slices.Contains(caps, c)
}
