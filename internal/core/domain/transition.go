package domain

import (
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
)

// The operations that move a task in phase 2 (02#16.2), by their catalogue names.
const (
	OpTaskCreate         = "task.create"
	OpTaskReady          = "task.ready"
	OpTaskUnready        = "task.unready"
	OpTaskDecideApproval = "task.decide_approval"
	OpTaskBlock          = "task.block"
	OpTaskUnblock        = "task.unblock"
	OpTaskDrop           = "task.drop"
	OpTaskClose          = "task.close"
	OpTaskReopen         = "task.reopen"
	OpTaskUpdate         = "task.update"
)

// The operations that review a handed-in result (T-18, T-19).
const (
	OpReviewAccept         = "review.accept"
	OpReviewRequestChanges = "review.request_changes"
)

// Transition is one row of the transition table (02#13.3): the operation that may move a task
// from one of From to one of To, who may call it, and the status reasons it may set.
type Transition struct {
	ID      string
	Op      string
	From    []Status
	To      []Status
	Who     []Capability
	Reasons []StatusReason
	// Force marks the rows that end someone else's open attempt only with force (F-1).
	Force bool
}

// Transitions returns the transition table as data: the rows of 13.3 (T-01 to T-26). Any other
// change of status is refused (invalid_transition). A row with no Who is the attempt's actors'
// (T-06, T-10, T-11, T-15 to T-17) or the system's (T-08, T-09). T-13 and T-26 group related operations.
func Transitions() []Transition {
	open := []Status{
		StatusInbox, StatusReady, StatusClaimed, StatusInProgress, StatusNeedsOwner,
		StatusBlocked, StatusInReview,
	}
	produce, owner := []Capability{CapProduce}, []Capability{CapAdmin, CapRelay}
	reviewer := []Capability{CapAdmin, CapRelay, CapProduce} // produce unless the attempt's own actor (S-31)
	held := []Status{StatusClaimed, StatusInProgress}
	waiting, ends := []Status{StatusNeedsOwner}, []Status{StatusInProgress, StatusReady, StatusInbox} // a wait and where it ends (T-13)
	return append([]Transition{
		{ID: "T-01", Op: OpTaskCreate, From: []Status{StatusNew}, To: []Status{StatusInbox}, Who: produce},
		{ID: "T-02", Op: OpTaskReady, From: []Status{StatusInbox}, To: []Status{StatusReady}, Who: produce},
		{
			ID: "T-03", Op: OpTaskReady, From: []Status{StatusInbox}, To: []Status{StatusNeedsOwner}, Who: produce,
			Reasons: []StatusReason{ReasonApproval},
		},
		{
			ID: "T-04", Op: OpTaskUnready, From: []Status{StatusReady, StatusClaimed, StatusInProgress},
			To: []Status{StatusInbox}, Who: produce, Reasons: []StatusReason{ReasonUnreadied}, Force: true,
		},
		{
			ID: "T-05", Op: OpQueueClaim, From: []Status{StatusReady}, To: []Status{StatusClaimed},
			Who: []Capability{CapConsume, CapDispatch},
		},
		{ID: "T-06", Op: OpAttemptStart, From: []Status{StatusClaimed}, To: []Status{StatusInProgress}},
		{
			ID: "T-07", Op: OpAttemptRelease, From: held, To: []Status{StatusReady}, Who: produce,
			Reasons: []StatusReason{ReasonReleased}, Force: true,
		},
		{ID: "T-08", Op: OpLeaseSweep, From: held, To: []Status{StatusReady}, Reasons: []StatusReason{ReasonLeaseExpired}},
		{ID: "T-09", Op: OpLeaseSweep, From: held, To: []Status{StatusBlocked}, Reasons: []StatusReason{ReasonAttemptsExhausted}},
		{
			ID: "T-10", Op: OpAttemptHeartbeat, From: []Status{StatusReady, StatusBlocked}, To: held,
			Reasons: []StatusReason{ReasonRevived},
		},
		{ID: "T-11", Op: OpQuestionAsk, From: held, To: []Status{StatusNeedsOwner}, Reasons: []StatusReason{ReasonQuestion}},
		{
			ID: "T-12", Op: OpQuestionAsk, From: []Status{StatusInbox, StatusReady}, To: []Status{StatusNeedsOwner}, Who: produce,
			Reasons: []StatusReason{ReasonQuestion},
		},
		{
			ID: rowWaitEnds, Op: OpTaskDecideApproval, From: []Status{StatusNeedsOwner}, To: []Status{StatusReady, StatusInbox},
			Who: owner, Reasons: []StatusReason{ReasonApproved},
		},
		{ID: rowWaitEnds, Op: OpQuestionAnswer, From: waiting, To: ends, Who: owner, Reasons: []StatusReason{ReasonAnswered}},
		{ID: rowWaitEnds, Op: OpTaskUpdate, From: waiting, To: []Status{StatusInbox}, Who: produce, Reasons: []StatusReason{ReasonUnreadied}},
		{ID: rowWaitEnds, Op: OpQuestionWithdraw, From: waiting, To: ends, Who: produce, Reasons: []StatusReason{ReasonAnswered}},
		{
			ID: "T-14", Op: OpTaskDecideApproval, From: []Status{StatusNeedsOwner}, To: []Status{StatusInbox},
			Who: owner, Reasons: []StatusReason{ReasonApprovalDeclined},
		},
		{ID: "T-15", Op: OpAttemptFinish, From: []Status{StatusInProgress}, To: []Status{StatusDone}},
		{ID: "T-16", Op: OpAttemptFinish, From: []Status{StatusInProgress}, To: []Status{StatusInReview}},
		{
			ID: "T-17", Op: OpAttemptFinish, From: []Status{StatusInProgress}, To: []Status{StatusBlocked},
			Reasons: []StatusReason{ReasonAttemptPartial, ReasonAttemptBlocked, ReasonAttemptFailed},
		},
		{ID: "T-18", Op: OpReviewAccept, From: []Status{StatusInReview}, To: []Status{StatusDone}, Who: reviewer},
		{
			ID: "T-19", Op: OpReviewRequestChanges, From: []Status{StatusInReview}, To: []Status{StatusReady}, Who: reviewer,
			Reasons: []StatusReason{ReasonChangesRequested},
		},
		{
			ID: "T-20", Op: OpTaskBlock, From: []Status{StatusInbox, StatusReady, StatusClaimed, StatusInProgress},
			To: []Status{StatusBlocked}, Who: produce, Reasons: []StatusReason{ReasonManual, ReasonNoResponse}, Force: true,
		},
		{
			ID: "T-21", Op: OpTaskUnblock, From: []Status{StatusBlocked}, To: []Status{StatusReady, StatusInbox},
			Who: produce, Reasons: []StatusReason{ReasonUnblocked},
		},
		{ID: "T-22", Op: OpTaskDrop, From: open, To: []Status{StatusDropped}, Who: produce, Force: true},
		{
			ID: "T-23", Op: OpTaskClose, From: slices.DeleteFunc(slices.Clone(open), func(s Status) bool { return s == StatusInReview }),
			To: []Status{StatusDone}, Who: produce, Force: true,
		},
		{
			ID: "T-24", Op: OpTaskReopen, From: []Status{StatusDone, StatusDropped}, To: []Status{StatusInbox, StatusReady},
			Who: produce, Reasons: []StatusReason{ReasonReopened},
		},
	}, approvalTransitions(produce, reviewer, held, waiting)...)
}

// approvalTransitions are the rows that send work back to the owner's approval (T-25, T-26).
func approvalTransitions(produce, reviewer []Capability, held, waiting []Status) []Transition {
	return []Transition{
		{
			ID: "T-25", Op: OpTaskUpdate, From: []Status{StatusReady}, To: []Status{StatusNeedsOwner}, Who: produce,
			Reasons: []StatusReason{ReasonApproval},
		},
		{ID: rowReapproval, Op: OpAttemptRelease, From: held, To: waiting, Who: produce, Reasons: []StatusReason{ReasonApproval}, Force: true},
		{ID: rowReapproval, Op: OpLeaseSweep, From: held, To: waiting, Reasons: []StatusReason{ReasonApproval}},
		{ID: rowReapproval, Op: OpReviewRequestChanges, From: []Status{StatusInReview}, To: waiting, Who: reviewer, Reasons: []StatusReason{ReasonApproval}},
	}
}

const rowReapproval = "T-26"

// Move asks for a change of status: the operation and what the caller gave with it.
type Move struct {
	Op         string
	Note       *string        // the reason given; required by task.block, task.drop and task.close
	Code       StatusReason   // task.block: manual (the default) or no_response
	Resolution Resolution     // task.drop: any but completed
	BlockedOn  *string        // task.block: what the task waits for
	Approved   bool           // task.decide_approval: approved, else declined
	Ready      bool           // task.reopen: go on to ready if the ready rule holds
	Reapprove  bool           // task.reopen: the approval ended with the task (02#11.1, PK-5)
	Force      bool           // F-1
	ByHolder   bool           // the caller is one of the open attempt's actors
	Started    bool           // attempt.heartbeat's revival: the attempt had started (T-10)
	Exhausted  bool           // lease.sweep: the task has reached the limit of expired attempts (T-09)
	Outcome    AttemptOutcome // attempt.finish: the outcome handed in (T-15 to T-17)
	Facts      ReadyFacts
}

// Step is a decided move: the row taken and the status fields it sets (F-4).
type Step struct {
	Transition   string
	From, To     Status
	Reason       *StatusReason
	Note         *string
	ResumeStatus *Status
	Resolution   *Resolution
	BlockedOn    *string
}

// Transit decides where m takes t, by the table: the row, the target and the status fields. It
// changes nothing. A move with no row from t's status is refused with invalid_transition, which
// lists the operations allowed from it.
func Transit(t *Task, m Move) (Step, error) {
	if err := checkNote(m); err != nil {
		return Step{}, err
	}
	rows := rowsFor(m.Op, t.Status)
	if len(rows) == 0 {
		return Step{}, invalidTransition(t.Status)
	}
	if rows[0].Force && t.CurrentAttemptID != nil && !m.ByHolder && !m.Force {
		return Step{}, &RefusalError{Code: CodeTaskHeld, Detail: "someone else holds the task; force ends their attempt"}
	}
	s, err := decide(t, m)
	if err != nil {
		return Step{}, err
	}
	s.From, s.Note = t.Status, m.Note
	i := slices.IndexFunc(rows, func(r Transition) bool { return r.ID == s.Transition })
	if i < 0 || !slices.Contains(rows[i].To, s.To) {
		return Step{}, invalidTransition(t.Status)
	}
	return s, nil
}

// checkNote refuses a move whose words are longer than status_note holds (LineMax characters,
// 02#18). Every move writes its note to status_note, so a longer one is validation_failed, not a
// failed write (ERG-1330); the note is the call's reason, or its note for an approval or review.
func checkNote(m Move) error {
	if m.Note == nil || utf8.RuneCountInString(*m.Note) <= LineMax {
		return nil
	}
	field := fieldReason
	switch m.Op {
	case OpTaskDecideApproval, OpReviewAccept, OpReviewRequestChanges:
		field = fieldNote
	}
	i := tooLong(LineMax, "is longer than %d characters, the most the task's status_note holds")
	return &RefusalError{Code: CodeValidationFailed, Detail: "the " + field + " is not valid", Fields: []FieldProblem{i.of(field)}}
}

func decide(t *Task, m Move) (Step, error) {
	switch m.Op {
	case OpTaskCreate:
		return Step{Transition: "T-01", To: StatusInbox}, nil
	case OpTaskReady:
		return ready(t, m)
	case OpTaskUnready:
		return Step{Transition: "T-04", To: StatusInbox, Reason: new(ReasonUnreadied)}, nil
	case OpTaskDecideApproval, OpQuestionAsk, OpQuestionAnswer, OpQuestionWithdraw:
		return ownerStep(t, m), nil
	case OpTaskBlock:
		return block(t, m)
	case OpTaskUnblock:
		return Step{Transition: "T-21", To: resume(t, m.Facts, false), Reason: new(ReasonUnblocked)}, nil
	case OpTaskDrop:
		if !slices.Contains(dropResolutions(), m.Resolution) {
			return Step{}, invalidField("resolution", FieldNotAllowed, "must be wont_do, duplicate, superseded or obsolete")
		}
		return closing("T-22", StatusDropped, m.Resolution, m.Note)
	case OpTaskClose:
		return closing("T-23", StatusDone, ResolutionCompleted, m.Note)
	case OpTaskReopen:
		return reopen(t, m), nil
	case OpQueueClaim, OpAttemptStart, OpAttemptRelease, OpLeaseSweep, OpAttemptHeartbeat:
		return attemptStep(t, m)
	case OpAttemptFinish:
		return finishStep(t, m)
	case OpReviewAccept, OpReviewRequestChanges:
		return reviewStep(t, m)
	default: // task.update
		if t.Status == StatusNeedsOwner {
			// Cancelling an approval request is not consent to start work.
			return Step{Transition: rowWaitEnds, To: StatusInbox, Reason: new(ReasonUnreadied)}, nil
		}
		return waitFor(ReasonApproval, "T-25"), nil
	}
}

// A requirement added during a claim gates the next attempt, including review rework (AP-1).
func requeue(t *Task, row string, reason StatusReason) Step {
	if ApprovalPending(t) {
		return waitFor(ReasonApproval, rowReapproval)
	}
	return Step{Transition: row, To: StatusReady, Reason: new(reason)}
}

// reviewStep decides where a review takes a task in review (T-18, T-19): done with resolution
// completed, or back to ready with a note that says what has to change.
func reviewStep(t *Task, m Move) (Step, error) {
	if m.Op == OpReviewAccept {
		return Step{Transition: "T-18", To: StatusDone, Resolution: new(ResolutionCompleted)}, nil
	}
	if m.Note == nil {
		return Step{}, invalidField("note", FieldRequired, "is required: what has to change")
	}
	return requeue(t, "T-19", ReasonChangesRequested), nil
}

// rowWaitEnds is T-13: the wait in needs_owner ends, by an approval, an answer or a withdrawal.
const rowWaitEnds = "T-13"

// ownerStep decides the rows of what waits for the owner: an approval decided (T-13, T-14), a
// question asked under a claim (T-11) or on a task no one holds (T-12), answered or withdrawn (T-13).
func ownerStep(t *Task, m Move) Step {
	switch {
	case m.Op == OpTaskDecideApproval && !m.Approved:
		return Step{Transition: "T-14", To: StatusInbox, Reason: new(ReasonApprovalDeclined)}
	case m.Op == OpTaskDecideApproval:
		return Step{Transition: rowWaitEnds, To: resume(t, m.Facts, true), Reason: new(ReasonApproved)}
	case m.Op != OpQuestionAsk:
		return Step{Transition: rowWaitEnds, To: resume(t, m.Facts, false), Reason: new(ReasonAnswered)}
	case t.Status == StatusClaimed || t.Status == StatusInProgress:
		return Step{Transition: "T-11", To: StatusNeedsOwner, Reason: new(ReasonQuestion), ResumeStatus: new(StatusInProgress)}
	}
	return Step{Transition: "T-12", To: StatusNeedsOwner, Reason: new(ReasonQuestion), ResumeStatus: new(t.Status)}
}

// attemptStep decides the rows of a claim and its attempt (T-05 to T-10).
func attemptStep(t *Task, m Move) (Step, error) {
	switch m.Op {
	case OpQueueClaim:
		return Step{Transition: "T-05", To: StatusClaimed}, nil
	case OpAttemptStart:
		return Step{Transition: "T-06", To: StatusInProgress}, nil
	case OpAttemptRelease:
		if m.Note == nil {
			return Step{}, invalidField("reason", FieldRequired, "is required")
		}
		return requeue(t, "T-07", ReasonReleased), nil
	case OpLeaseSweep:
		if m.Exhausted {
			return Step{
				Transition: "T-09", To: StatusBlocked, Reason: new(ReasonAttemptsExhausted), ResumeStatus: new(StatusReady),
			}, nil
		}
		return requeue(t, "T-08", ReasonLeaseExpired), nil
	}
	to := StatusClaimed // T-10: back where the attempt was
	if m.Started {
		to = StatusInProgress
	}
	return Step{Transition: "T-10", To: to, Reason: new(ReasonRevived)}, nil
}

// finishStep decides where a result takes the task (T-15 to T-17): done with resolution completed,
// in_review when the task asks for review, or blocked by the outcome's reason, ready again once a
// Producer unblocks it.
func finishStep(t *Task, m Move) (Step, error) {
	switch m.Outcome {
	case OutcomeDone:
		if t.ReviewRequired {
			return Step{Transition: "T-16", To: StatusInReview}, nil
		}
		return Step{Transition: "T-15", To: StatusDone, Resolution: new(ResolutionCompleted)}, nil
	case OutcomePartial, OutcomeBlocked, OutcomeFailed:
		reason := map[AttemptOutcome]StatusReason{
			OutcomePartial: ReasonAttemptPartial, OutcomeBlocked: ReasonAttemptBlocked, OutcomeFailed: ReasonAttemptFailed,
		}[m.Outcome]
		return Step{Transition: "T-17", To: StatusBlocked, Reason: &reason, ResumeStatus: new(StatusReady), BlockedOn: m.BlockedOn}, nil
	case OutcomeReleased, OutcomeExpired, OutcomeCancelled:
	}
	return Step{}, invalidField(fieldOutcome, FieldNotAllowed, "must be done, partial, blocked or failed")
}

func ready(t *Task, m Move) (Step, error) {
	if missing := ReadyMissing(t, m.Facts); len(missing) > 0 {
		return Step{}, &RefusalError{Code: CodeNotReady, Detail: "the ready rule does not hold", Missing: missing}
	}
	if ApprovalPending(t) {
		return waitFor(ReasonApproval, "T-03"), nil
	}
	return Step{Transition: "T-02", To: StatusReady}, nil
}

func reopen(t *Task, m Move) Step {
	to := StatusInbox
	if m.Ready && len(ReadyMissing(t, m.Facts)) == 0 && !ApprovalPending(t) && (!m.Reapprove || !t.RequiresApproval) {
		to = StatusReady
	}
	return Step{Transition: "T-24", To: to, Reason: new(ReasonReopened)}
}

func block(t *Task, m Move) (Step, error) {
	if m.Note == nil {
		return Step{}, invalidField("reason", FieldRequired, "is required")
	}
	code := m.Code
	if code == "" {
		code = ReasonManual
	}
	if code != ReasonManual && code != ReasonNoResponse {
		return Step{}, invalidField("reason_code", FieldNotAllowed, "must be manual or no_response")
	}
	back := StatusReady
	if t.Status == StatusInbox {
		back = StatusInbox
	}
	return Step{Transition: "T-20", To: StatusBlocked, Reason: &code, ResumeStatus: &back, BlockedOn: m.BlockedOn}, nil
}

func closing(id string, to Status, r Resolution, note *string) (Step, error) {
	if note == nil {
		return Step{}, invalidField("reason", FieldRequired, "is required")
	}
	return Step{Transition: id, To: to, Resolution: &r}, nil
}

// waitFor is a move to needs_owner that returns to ready when the wait ends (AP-1, AP-3).
func waitFor(reason StatusReason, id string) Step {
	return Step{Transition: id, To: StatusNeedsOwner, Reason: &reason, ResumeStatus: new(StatusReady)}
}

// resume is where a task goes when a wait ends: its resume status, but ready only while the
// ready rule holds and no approval is pending (T-13, T-21); inbox otherwise.
func resume(t *Task, f ReadyFacts, approved bool) Status {
	to := StatusReady
	if t.ResumeStatus != nil {
		to = *t.ResumeStatus
	}
	if to == StatusReady && (len(ReadyMissing(t, f)) > 0 || (ApprovalPending(t) && !approved)) {
		return StatusInbox
	}
	return to
}

// ApplyStep writes a decided step to t at now (F-4): status, reason, note and the time it
// changed; resume status and blocked_on only while waiting or blocked; resolution and
// closed_at only while closed, so a reopen clears them with result_attempt_id.
func ApplyStep(t *Task, s Step, now time.Time) {
	now = StorageTime(now)
	if !s.From.Open() && s.From != StatusNew {
		t.ResultAttemptID = nil
	}
	t.Status, t.StatusReason, t.StatusNote, t.StatusChangedAt = s.To, s.Reason, s.Note, now
	t.ResumeStatus, t.BlockedOn, t.Resolution, t.ClosedAt = s.ResumeStatus, s.BlockedOn, s.Resolution, nil
	switch s.To {
	case StatusReady:
		t.ReadyAt = &now
		if t.FirstReadyAt == nil {
			t.FirstReadyAt = &now
		}
	case StatusDone, StatusDropped:
		t.ClosedAt = &now
	case StatusClaimed:
		if t.FirstClaimedAt == nil {
			t.FirstClaimedAt = &now
		}
	case StatusInProgress:
		if t.FirstStartedAt == nil {
			t.FirstStartedAt = &now
		}
	case StatusNew, StatusInbox, StatusNeedsOwner, StatusBlocked, StatusInReview:
	}
}

func rowsFor(op string, from Status) []Transition {
	return slices.DeleteFunc(Transitions(), func(r Transition) bool {
		return r.Op != op || !slices.Contains(r.From, from)
	})
}

// AllowedFrom lists the operations the table allows from status s, sorted.
func AllowedFrom(s Status) []string {
	var ops []string
	for _, r := range Transitions() {
		if slices.Contains(r.From, s) && !slices.Contains(ops, r.Op) {
			ops = append(ops, r.Op)
		}
	}
	slices.Sort(ops)
	return ops
}

func invalidTransition(s Status) error {
	return &RefusalError{
		Code: CodeInvalidTransition, Status: s, Allowed: AllowedFrom(s),
		Detail: fmt.Sprintf("the state machine allows no such move from %q", s),
	}
}

func invalidField(name string, code FieldCode, problem string) error {
	return &RefusalError{
		Code: CodeValidationFailed, Detail: "the move is not valid",
		Fields: []FieldProblem{{Field: name, Code: code, Problem: problem}},
	}
}

func dropResolutions() []Resolution {
	return []Resolution{ResolutionWontDo, ResolutionDuplicate, ResolutionSuperseded, ResolutionObsolete}
}
