package ops

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The fields question calls name in their refusals (fieldCursor is attempt_read.go's).
const fieldNote, fieldAttemptArg = "note", "attempt"

// The question operations (02#11, 08#8; C-10, C-11, P-19, rule Q-7).
const (
	OpQuestionAsk      = domain.OpQuestionAsk
	OpQuestionAnswer   = domain.OpQuestionAnswer
	OpQuestionWithdraw = domain.OpQuestionWithdraw
	OpQuestionList     = domain.OpQuestionList
)

// QuestionAsk is what question.ask takes: the task by id or key, the question, the asking attempt
// (optional: the task's open attempt when its actor asks) and the event's reason.
type QuestionAsk struct {
	Task     string               `json:"task"`
	Question domain.QuestionInput `json:"question"`
	Attempt  *string              `json:"attempt,omitempty"`
	Reason   *string              `json:"reason,omitempty"`
}

// QuestionAnswer is what question.answer takes: the question by id or key (Q-17), the owner's words,
// the option chosen, whether it revises an answer (Q-6) and the event's reason.
type QuestionAnswer struct {
	ExpectedVersion *int64  `json:"expected_version,omitempty"`
	Question        string  `json:"question"`
	Answer          *string `json:"answer,omitempty"`
	ChosenOption    *string `json:"chosen_option,omitempty"`
	Revision        bool    `json:"revision,omitempty"`
	Reason          *string `json:"reason,omitempty"`
}

// QuestionWithdraw is what question.withdraw takes: the question and the note (Q-7: required).
type QuestionWithdraw struct {
	Question string  `json:"question"`
	Note     *string `json:"note,omitempty"`
	Reason   *string `json:"reason,omitempty"`
}

// QuestionList is what question.list takes: the states (open when none), the tasks by id or key,
// blocking, the cursor (the number of the last question of the page before) and how many.
type QuestionList struct {
	States   []string
	Tasks    []string
	Blocking *bool
	Cursor   string
	Limit    int
}

// QuestionView is a question as the surfaces show it: the actors by handle and its task's
// last_event_seq.
type QuestionView struct {
	Question           domain.Question `json:"question"`
	AskedBy            string          `json:"asked_by"`
	AnsweredBy         *string         `json:"answered_by,omitempty"`
	AnsweredOnBehalfOf *string         `json:"answered_on_behalf_of,omitempty"`
	LastEventSeq       int64           `json:"last_event_seq"`
}

// QuestionResult is a question write's answer: the question and its task as they now stand.
type QuestionResult struct {
	Question QuestionView `json:"question"`
	Task     domain.Task  `json:"task"`
}

// QuestionPage is a page of questions, oldest first; More says later ones were left out.
type QuestionPage struct {
	Questions []QuestionView
	More      bool
}

// AskQuestion is question.ask (Q-2; T-11, T-12; C-10). A blocking question moves the task to
// needs_owner: from claimed or in_progress by the attempt's actors, whose attempt then waits with its
// lease stopped (CL-7); from inbox or ready by a Producer. On a task already waiting it joins the
// others (Q-1). A question that does not block moves nothing and may be asked of any task (Q-8).
func (c *Core) AskQuestion(ctx context.Context, caller domain.Caller, in QuestionAsk) (QuestionResult, error) {
	out, err := write(ctx, c, caller, writeOp[QuestionAsk, *QuestionResult]{
		op: OpQuestionAsk, in: in, validate: checkAsk,
		body: underGraph(c, func(in QuestionAsk) bool { return in.Question.Blocking == nil || *in.Question.Blocking }, func(ctx context.Context, in QuestionAsk, now time.Time) (*QuestionResult, []effect, error) {
			return c.ask(ctx, caller, in, now)
		}),
	})
	if err != nil {
		return QuestionResult{}, err
	}
	return *out, nil
}

func checkAsk(in QuestionAsk) error {
	if in.Attempt != nil {
		if _, err := uuid.Parse(*in.Attempt); err != nil {
			return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the question is not valid", Fields: []domain.FieldProblem{
				{Field: fieldAttemptArg, Code: domain.FieldMalformed, Problem: "must be the id of your open attempt on the task"},
			}}
		}
	}
	return errors.Join(domain.CheckQuestion(in.Question), domain.CheckReason(in.Reason))
}

// asking is a question.ask's rows: the task as it was and is, and its open attempt when the caller
// is one of that attempt's actors.
type asking struct {
	before, task domain.Task
	attempt      *domain.Attempt
}

func (c *Core) ask(ctx context.Context, caller domain.Caller, in QuestionAsk, now time.Time) (*QuestionResult, []effect, error) {
	t, err := c.taskForUpdate(ctx, in.Task)
	if err != nil {
		return nil, nil, err
	}
	a := &asking{before: t, task: t}
	if a.attempt, err = c.askingAttempt(ctx, caller, &t, in.Attempt); err != nil {
		return nil, nil, err
	}
	blocking := in.Question.Blocking == nil || *in.Question.Blocking
	moved, err := c.askMove(ctx, caller, a, blocking, now)
	if err != nil {
		return nil, nil, err
	}
	n, err := c.ports.Questions.NextQuestionNumber(ctx)
	if err != nil {
		return nil, nil, err
	}
	base := domain.Question{ID: c.ports.IDs.New(), Number: n, TaskID: t.ID, AskedBy: caller.ActorID, CreatedAt: now}
	if a.attempt != nil {
		base.AttemptID = &a.attempt.ID
	}
	if len(in.Question.Options) == 0 {
		in.Question.Options = nil
	}
	q := domain.NewQuestion(base, in.Question)
	if err = c.ports.Questions.InsertQuestion(ctx, q); err != nil {
		return nil, nil, err
	}
	out := &QuestionResult{Task: a.task}
	effects, err := c.questionEffects(ctx, questionCall{
		op: OpQuestionAsk, before: a.before, task: &out.Task, moved: moved, event: questionEvent(OpQuestionAsk, nil, q, base.AttemptID, in.Reason),
	}, now)
	if err != nil {
		return nil, nil, err
	}
	out.Question = c.questionView(ctx, q, &out.Task)
	return out, effects, nil
}

// askingAttempt is the task's open attempt when the caller is one of its actors (CL-5), else nil.
// An attempt named must be that one.
func (c *Core) askingAttempt(ctx context.Context, caller domain.Caller, t *domain.Task, named *string) (*domain.Attempt, error) {
	var open *domain.Attempt
	if t.CurrentAttemptID != nil {
		a, err := c.ports.Attempts.Attempt(ctx, *t.CurrentAttemptID)
		if err != nil {
			return nil, err
		}
		if a.IsActor(caller.ActorID) {
			open = &a
		}
	}
	if named == nil {
		return open, nil
	}
	id := uuid.MustParse(*named) // validated
	if open != nil && open.ID == id {
		return open, nil
	}
	a, err := c.ports.Attempts.Attempt(ctx, id)
	switch {
	case errors.Is(err, ErrNotFound) || (err == nil && a.TaskID != t.ID):
		return nil, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityAttempt, Detail: "no attempt " + *named + " on this task"}
	case err != nil:
		return nil, err
	case !a.Open():
		return nil, c.attemptEnded(ctx, &a, t)
	}
	return nil, &domain.RefusalError{Code: domain.CodeForbidden, Detail: "only the attempt's holder or who claimed it asks in its name"}
}

// askMove decides what a question does to its task (Q-2): a blocking one moves it to needs_owner
// and stops the asking attempt's lease. It reports whether the task moved.
func (c *Core) askMove(ctx context.Context, caller domain.Caller, a *asking, blocking bool, now time.Time) (bool, error) {
	if a.attempt == nil {
		if err := c.mayProduce(ctx, caller, "a question on a task you do not hold needs the produce capability"); err != nil {
			return false, err
		}
	}
	if blocking && a.attempt == nil && a.task.CurrentAttemptID != nil {
		return false, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the question is not valid", Fields: []domain.FieldProblem{
			{Field: "blocking", Code: domain.FieldNotAllowed, Problem: "must be false: someone else holds the task, so a Producer's question cannot stop it (02#16.2)"},
		}}
	}
	if !blocking || a.task.Status == domain.StatusNeedsOwner {
		return false, nil
	}
	step, err := domain.Transit(&a.task, domain.Move{Op: OpQuestionAsk, ByHolder: a.attempt != nil})
	if err != nil {
		return false, err
	}
	domain.ApplyStep(&a.task, step, now)
	if a.attempt == nil {
		return true, nil
	}
	if a.attempt.StartedAt == nil { // T-06: a question starts a claimed attempt by itself
		if err := c.checkFirstStart(ctx, &a.task, true); err != nil {
			return false, err
		}
		a.attempt.StartedAt = new(domain.StorageTime(now))
	}
	a.attempt.State, a.attempt.LeaseExpiresAt = domain.AttemptWaiting, nil // CL-7: the clock stops
	return true, c.ports.Attempts.UpdateAttempt(ctx, *a.attempt)
}

// mayProduce refuses a caller whose actor or token lacks produce, with detail.
func (c *Core) mayProduce(ctx context.Context, caller domain.Caller, detail string) error {
	if err := c.mayForce(ctx, caller, ""); err != nil {
		r, _ := domain.RefusalOf(err)
		r.Detail = detail
		return r
	}
	return nil
}

// questionEffects writes the task after a question call and returns the call's events: when the task
// moved, the one about the task (its version up by one), then the one about the question. A task
// that did not move keeps its version; its last activity moves (as a comment's, CM-4).
// questionCall is what a question call wrote, for questionEffects: the task before and after the
// call, whether it moved, and the event about the question.
type questionCall struct {
	op     string
	before domain.Task
	task   *domain.Task
	moved  bool
	event  *domain.Event
}

func (c *Core) questionEffects(ctx context.Context, w questionCall, now time.Time) ([]effect, error) {
	op, before, t, moved, q := w.op, w.before, w.task, w.moved, w.event
	t.LastActivityAt = now
	if moved {
		t.Version, t.UpdatedAt = before.Version+1, now
	}
	if err := c.ports.Tasks.UpdateTask(ctx, *t); err != nil {
		return nil, err
	}
	var effects []effect
	if moved { // the task's event first: it takes the new version, which the question's then carries
		from, to := before.Status, t.Status
		effects = append(effects, effect{event: &domain.Event{
			Action: op, Entity: domain.EntityTask, EntityID: t.ID, AttemptID: t.CurrentAttemptID, Changes: domain.TaskChanges(&before, t),
			FromStatus: &from, ToStatus: &to, Reason: q.Reason,
		}, task: t})
	}
	return append(effects, effect{event: q, task: t}), nil
}

func questionEvent(op string, before *domain.Question, q domain.Question, attempt *uuid.UUID, reason *string) *domain.Event {
	return &domain.Event{
		Action: op, Entity: domain.EntityQuestion, EntityID: q.ID, AttemptID: attempt,
		Changes: domain.QuestionChanges(before, q), Reason: reason,
	}
}

// questionView is q as the surfaces show it, its actors by handle.
func (c *Core) questionView(ctx context.Context, q domain.Question, t *domain.Task) QuestionView {
	q.Key, q.Risky = domain.QuestionKey(q.Number), q.NeedsPasskey()
	v := QuestionView{Question: q, AskedBy: c.handleOf(ctx, q.AskedBy)}
	if t != nil {
		v.LastEventSeq = t.LastEventSeq
	}
	if q.AnsweredBy != nil {
		v.AnsweredBy = new(c.handleOf(ctx, *q.AnsweredBy))
	}
	if q.AnsweredOnBehalfOf != nil {
		v.AnsweredOnBehalfOf = new(c.handleOf(ctx, *q.AnsweredOnBehalfOf))
	}
	return v
}

// AnswerQuestion is question.answer (Q-3, Q-5, Q-6; T-13; P-19, C-11): the owner's words kept
// verbatim, by the owner or relayed on the owner's behalf. When the task waits on nothing else it
// goes back where it was: in_progress under the same attempt, running with a fresh lease, or ready
// (the ready rule checked again, else inbox). A second answer is refused unless it is a revision,
// which replaces the answer; the event keeps the first.
func (c *Core) AnswerQuestion(ctx context.Context, caller domain.Caller, in QuestionAnswer) (QuestionResult, error) {
	out, err := write(ctx, c, caller, writeOp[QuestionAnswer, *QuestionResult]{
		op: OpQuestionAnswer, in: in,
		validate: func(in QuestionAnswer) error {
			return errors.Join(domain.CheckAnswer(in.Answer, in.ChosenOption), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in QuestionAnswer, now time.Time) (*QuestionResult, []effect, error) {
			q, t, err := c.questionForUpdate(ctx, in.Question)
			if err == nil {
				err = domain.CheckChosen(&q, in.ChosenOption)
			}
			switch {
			case err != nil:
				return nil, nil, err
			case q.State == domain.QuestionWithdrawn:
				return nil, nil, domain.QuestionClosedError(&q, "the question was withdrawn: it takes no answer")
			case q.State == domain.QuestionAnswered && !in.Revision:
				return nil, nil, domain.QuestionClosedError(&q, "the question is answered: send the new answer as a revision to replace it (Q-6)")
			}
			if q.NeedsPasskey() {
				if err = checkReviewed(t.Version, in.ExpectedVersion); err != nil {
					return nil, nil, err
				}
				if err = c.ownerPasskey(ctx, caller, answerIntent(&q, in), now); err != nil {
					return nil, nil, err
				}
			}
			before := q
			var behalf *uuid.UUID
			if caller.OnBehalfOf != "" { // step 2 let only the owner through (A-3)
				behalf = new(domain.OwnerActorID())
			}
			q.Answered(*in.Answer, in.ChosenOption, caller.ActorID, behalf, now)
			return c.closeQuestion(ctx, questionClose{op: OpQuestionAnswer, before: before, after: q, task: t, reason: in.Reason}, now)
		},
	})
	if err != nil {
		return QuestionResult{}, err
	}
	return *out, nil
}

// WithdrawQuestion is question.withdraw (Q-7; T-13): its asker or a Producer closes an open question
// with a note, and the task goes on as after an answer.
func (c *Core) WithdrawQuestion(ctx context.Context, caller domain.Caller, in QuestionWithdraw) (QuestionResult, error) {
	out, err := write(ctx, c, caller, writeOp[QuestionWithdraw, *QuestionResult]{
		op: OpQuestionWithdraw, in: in, validate: checkWithdraw,
		body: func(ctx context.Context, in QuestionWithdraw, now time.Time) (*QuestionResult, []effect, error) {
			q, t, err := c.questionForUpdate(ctx, in.Question)
			if err == nil && q.AskedBy != caller.ActorID {
				err = c.mayProduce(ctx, caller, "withdrawing a question someone else asked needs the produce capability (Q-7)")
			}
			switch {
			case err != nil:
				return nil, nil, err
			case q.State != domain.QuestionOpen:
				return nil, nil, domain.QuestionClosedError(&q, "the question is closed already")
			}
			before := q
			q.Withdrawn(in.Note, now)
			return c.closeQuestion(ctx, questionClose{op: OpQuestionWithdraw, before: before, after: q, task: t, reason: in.Reason}, now)
		},
	})
	if err != nil {
		return QuestionResult{}, err
	}
	return *out, nil
}

func checkWithdraw(in QuestionWithdraw) error {
	if in.Note == nil {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the withdrawal is not valid", Fields: []domain.FieldProblem{
			{Field: fieldNote, Code: domain.FieldRequired, Problem: "is required: why the question no longer needs the owner (Q-7)"},
		}}
	}
	if err := domain.CheckReason(in.Note); err != nil {
		r, _ := domain.RefusalOf(err)
		r.Fields[0].Field = fieldNote
		return r
	}
	return domain.CheckReason(in.Reason)
}

// closeQuestion writes an answered or withdrawn question and ends its task's wait when nothing else
// holds it (Q-3).
// questionClose is an answer or a withdrawal for closeQuestion: the question before and after it, its
// task and the call's reason.
type questionClose struct {
	op            string
	before, after domain.Question
	task          domain.Task
	reason        *string
}

func (c *Core) closeQuestion(ctx context.Context, w questionClose, now time.Time) (*QuestionResult, []effect, error) {
	op, before, q, t := w.op, w.before, w.after, w.task
	if err := c.ports.Questions.UpdateQuestion(ctx, q); err != nil {
		return nil, nil, err
	}
	out := &QuestionResult{Task: t}
	moved := false
	if before.State == domain.QuestionOpen && q.Blocking {
		var err error
		if moved, err = c.endWait(ctx, op, &out.Task, now); err != nil {
			return nil, nil, err
		}
	}
	effects, err := c.questionEffects(ctx, questionCall{op: op, before: t, task: &out.Task, moved: moved, event: questionEvent(op, &before, q, q.AttemptID, w.reason)}, now)
	if err != nil {
		return nil, nil, err
	}
	out.Question = c.questionView(ctx, q, &out.Task)
	return out, effects, nil
}

// endWait preserves a separate approval wait. A question asked before task.ready
// returns to inbox, where the next ready request still has to obtain approval.
// Resuming in_progress also renews the attempt lease (CL-7).
func (c *Core) endWait(ctx context.Context, op string, t *domain.Task, now time.Time) (bool, error) {
	asked := t.StatusReason != nil && *t.StatusReason == domain.ReasonQuestion
	if t.Status != domain.StatusNeedsOwner || domain.ApprovalWait(t) {
		return false, nil
	}
	facts, err := c.readyFacts(ctx, t)
	if err != nil {
		return false, err
	}
	if facts.OpenBlockingQuestions > 0 {
		if op == domain.OpTaskUpdate && !asked {
			t.StatusReason = new(domain.ReasonQuestion)
			return true, nil
		}
		return false, nil
	}
	step, err := domain.Transit(t, domain.Move{Op: op, Facts: facts})
	if err != nil {
		return false, err
	}
	domain.ApplyStep(t, step, now)
	if step.To != domain.StatusInProgress || t.CurrentAttemptID == nil {
		t.CurrentAttemptID = nil
		return true, nil
	}
	a, err := c.ports.Attempts.Attempt(ctx, *t.CurrentAttemptID)
	if err != nil {
		return false, err
	}
	terms, err := c.leaseTerms(ctx, a.TaskLane)
	if err != nil {
		return false, err
	}
	a.State = domain.AttemptRunning
	a.Renew(now, terms.lease)
	return true, c.ports.Attempts.UpdateAttempt(ctx, a)
}

// openBlocking counts a task's open blocking questions (I-7; the ready rule's item 3).
func (c *Core) openBlocking(ctx context.Context, task uuid.UUID) (int, error) {
	qs, err := c.ports.Questions.TaskQuestions(ctx, task)
	n := 0
	for _, q := range qs {
		if q.State == domain.QuestionOpen && q.Blocking {
			n++
		}
	}
	return n, err
}

// withdrawBlocking is Q-7 for a task that is dropped or closed: its open blocking questions are
// withdrawn with the call's reason as the note; a question that does not block stays open (Q-8).
// It returns an event about each.
func (c *Core) withdrawBlocking(ctx context.Context, op string, task uuid.UUID, note *string, now time.Time) ([]*domain.Event, error) {
	qs, err := c.ports.Questions.TaskQuestions(ctx, task)
	var events []*domain.Event
	for _, q := range qs {
		if err != nil || q.State != domain.QuestionOpen || !q.Blocking {
			continue
		}
		before := q
		q.Withdrawn(note, now)
		err = c.ports.Questions.UpdateQuestion(ctx, q)
		events = append(events, questionEvent(op, &before, q, nil, note))
	}
	return events, err
}

// questionForUpdate reads a question by id or key with its task locked, then the question again as
// it is under that lock.
func (c *Core) questionForUpdate(ctx context.Context, ref string) (domain.Question, domain.Task, error) {
	id, err := c.questionID(ctx, ref)
	if err != nil {
		return domain.Question{}, domain.Task{}, err
	}
	q, err := c.ports.Questions.Question(ctx, id)
	if err != nil {
		return domain.Question{}, domain.Task{}, err
	}
	t, err := c.taskForUpdate(ctx, q.TaskID.String())
	if err == nil {
		q, err = c.ports.Questions.Question(ctx, id)
	}
	return q, t, err
}

// questionID is the id of the question ref names: its id, or its key such as Q-17 (RF-09).
func (c *Core) questionID(ctx context.Context, ref string) (uuid.UUID, error) {
	missing := &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityQuestion, Detail: "no question " + ref}
	if id, err := uuid.Parse(ref); err == nil {
		if _, err := c.ports.Questions.Question(ctx, id); errors.Is(err, ErrNotFound) {
			return uuid.Nil, missing
		}
		return id, nil
	}
	n, ok := domain.QuestionNumber(ref)
	if !ok {
		return uuid.Nil, missing
	}
	id, err := c.ports.Questions.QuestionIDByNumber(ctx, n)
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, missing
	}
	return id, err
}

// ListQuestions is question.list (04#7): a page of questions by state, task and blocking, oldest
// first. With no filter it is the open ones: what waits for the owner (08#8.1).
func (c *Core) ListQuestions(ctx context.Context, caller domain.Caller, in QuestionList) (QuestionPage, error) {
	return read(ctx, c, caller, OpQuestionList, func(ctx context.Context) (QuestionPage, error) {
		limit, err := Page{Limit: in.Limit}.check()
		var q QuestionQuery
		if err == nil {
			q, err = c.questionQuery(ctx, in)
		}
		if err != nil {
			return QuestionPage{}, err
		}
		q.Limit = limit + 1
		rows, err := c.ports.Questions.ListQuestions(ctx, q)
		if err != nil {
			return QuestionPage{}, err
		}
		page := QuestionPage{More: len(rows) > limit, Questions: []QuestionView{}}
		tasks := map[uuid.UUID]*domain.Task{}
		for _, row := range rows[:min(len(rows), limit)] {
			if _, ok := tasks[row.TaskID]; !ok {
				t, err := c.ports.Tasks.Task(ctx, row.TaskID)
				if err != nil {
					return QuestionPage{}, err
				}
				tasks[row.TaskID] = &t
			}
			page.Questions = append(page.Questions, c.questionView(ctx, row, tasks[row.TaskID]))
		}
		return page, nil
	})
}

func (c *Core) questionQuery(ctx context.Context, in QuestionList) (QuestionQuery, error) {
	bad := func(field, problem string) error {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: filterNotValid, Fields: []domain.FieldProblem{
			{Field: field, Code: domain.FieldNotAllowed, Problem: problem},
		}}
	}
	q := QuestionQuery{Filter: domain.QuestionFilter{Blocking: in.Blocking}}
	for _, s := range in.States {
		if !domain.QuestionStateValid(s) {
			return q, bad("state", "must be open, answered or withdrawn")
		}
		q.Filter.States = append(q.Filter.States, domain.QuestionState(s))
	}
	for _, ref := range in.Tasks {
		t, err := c.task(ctx, ref)
		if err != nil {
			return q, err
		}
		q.Filter.Tasks = append(q.Filter.Tasks, t.ID)
	}
	if in.Cursor != "" {
		n, err := strconv.ParseInt(in.Cursor, 10, 64)
		if err != nil || n < 1 {
			return q, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: pageNotValid, Fields: []domain.FieldProblem{
				{Field: fieldCursor, Code: domain.FieldMalformed, Problem: "must be the next_cursor of a page of questions"},
			}}
		}
		q.After = n
	}
	return q, nil
}

// taskQuestions are a task's questions for the bundle and task.get: open ones first, then by number
// (04#8), each as the surfaces show it.
func (c *Core) taskQuestions(ctx context.Context, t *domain.Task) ([]QuestionView, error) {
	qs, err := c.ports.Questions.TaskQuestions(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(qs, domain.QuestionSort)
	out := make([]QuestionView, 0, len(qs))
	for _, q := range qs {
		out = append(out, c.questionView(ctx, q, t))
	}
	return out, nil
}
