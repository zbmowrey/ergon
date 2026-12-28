package ops_test

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's questions (TS-2, W4-06): question.ask by the attempt's actors or a Producer, a
// blocking one moving the task to needs_owner (T-11, T-12) and stopping the attempt's lease;
// question.answer by the owner and question.withdraw by the asker or a Producer, which end the wait
// when nothing else holds it (Q-3, T-13); question.list writes nothing. A call that moves the task
// writes two events: the task's, then the question's at the same version.

func (m *model) questionAsk(rt *rapid.T) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	in := ops.QuestionAsk{Task: ref, Question: domain.QuestionInput{
		Body:     rapid.SampledFrom([]*string{new("Which way?"), new("Which way?"), nil, new(" ")}).Draw(rt, "body"),
		Blocking: new(rapid.Bool().Draw(rt, "blocking")),
	}}
	code, moves := m.expectAsk(rt, c, in, i)
	before := m.written()
	got, err := m.h.AskQuestion(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpQuestionAsk, before, code, err) {
		return
	}
	if moves && got.Task.Status != domain.StatusNeedsOwner || !moves && got.Task.Status != m.tasks[i].Status {
		rt.Fatalf("question.ask %+v moved the task to %s (moves: %v)", in, got.Task.Status, moves)
	}
	m.questionWritten(rt, before, ops.OpQuestionAsk, i, got.Task)
	m.questions = append(m.questions, m.storedQuestion(rt, got.Question.Question.ID))
}

// expectAsk is the code question.ask is refused with ("" when accepted) and whether it moves the task.
func (m *model) expectAsk(rt *rapid.T, c domain.Caller, in ops.QuestionAsk, i int) (domain.Code, bool) {
	switch {
	case m.admits(rt, c, domain.CapRead) != "":
		return domain.CodeForbidden, false
	case codeOf(domain.CheckQuestion(in.Question)) != "":
		return domain.CodeValidationFailed, false
	case i < 0:
		return domain.CodeNotFound, false
	}
	t := m.tasks[i]
	byActor := false
	if t.CurrentAttemptID != nil {
		a, err := m.h.Store.Attempt(context.Background(), *t.CurrentAttemptID)
		if err != nil {
			rt.Fatalf("the open attempt of %s: %v", t.Key, err)
		}
		byActor = a.IsActor(c.ActorID)
	}
	blocking := *in.Question.Blocking
	switch {
	case !byActor && m.admits(rt, c, domain.CapProduce) != "":
		return domain.CodeForbidden, false
	case blocking && !byActor && t.CurrentAttemptID != nil:
		return domain.CodeValidationFailed, false
	case !blocking || t.Status == domain.StatusNeedsOwner:
		return "", false
	case slices.Contains([]domain.Status{domain.StatusClaimed, domain.StatusInProgress, domain.StatusInbox, domain.StatusReady}, t.Status):
		return "", true
	}
	return domain.CodeInvalidTransition, false
}

func (m *model) questionAnswer(rt *rapid.T) {
	c := caller(rt)
	if sometimes(rt, 2, "as the owner") {
		c.ActorID = domain.OwnerActorID()
	}
	qi, ref := m.drawQuestion(rt)
	in := ops.QuestionAnswer{
		Question: ref, Answer: rapid.SampledFrom([]*string{new("B, please"), new("B, please"), nil, new(" ")}).Draw(rt, "answer"),
		ChosenOption: rapid.SampledFrom([]*string{nil, nil, new("b")}).Draw(rt, "chosen"), Revision: rapid.Bool().Draw(rt, "revision"),
	}
	code := m.admits(rt, c, domain.CapAdmin)
	switch {
	case code != "":
	case codeOf(domain.CheckAnswer(in.Answer, in.ChosenOption)) != "":
		code = domain.CodeValidationFailed
	case qi < 0:
		code = domain.CodeNotFound
	case in.ChosenOption != nil: // the model's questions offer no options
		code = domain.CodeValidationFailed
	case m.questions[qi].State == domain.QuestionWithdrawn, m.questions[qi].State == domain.QuestionAnswered && !in.Revision:
		code = domain.CodeQuestionClosed
	}
	m.closeQuestion(rt, ops.OpQuestionAnswer, qi, code, func() (ops.QuestionResult, error) {
		return m.h.AnswerQuestion(context.Background(), c, in)
	})
}

func (m *model) questionWithdraw(rt *rapid.T) {
	c := caller(rt)
	qi, ref := m.drawQuestion(rt)
	in := ops.QuestionWithdraw{Question: ref, Note: rapid.SampledFrom([]*string{new("moot"), new("moot"), nil, new(" ")}).Draw(rt, "note")}
	code := m.admits(rt, c, domain.CapRead)
	switch {
	case code != "":
	case in.Note == nil || codeOf(domain.CheckReason(in.Note)) != "":
		code = domain.CodeValidationFailed
	case qi < 0:
		code = domain.CodeNotFound
	case m.questions[qi].AskedBy != c.ActorID && m.admits(rt, c, domain.CapProduce) != "":
		code = domain.CodeForbidden
	case m.questions[qi].State != domain.QuestionOpen:
		code = domain.CodeQuestionClosed
	}
	m.closeQuestion(rt, ops.OpQuestionWithdraw, qi, code, func() (ops.QuestionResult, error) {
		return m.h.WithdrawQuestion(context.Background(), c, in)
	})
}

// closeQuestion makes an answer or a withdrawal and holds it to the model: refused with code, or
// accepted, ending the task's wait when nothing else holds it (Q-3).
func (m *model) closeQuestion(rt *rapid.T, op string, qi int, code domain.Code, call func() (ops.QuestionResult, error)) {
	moves, want := false, domain.Status("")
	if code == "" {
		moves, want = m.expectEnd(rt, op, qi)
	}
	before := m.written()
	got, err := call()
	if m.refusedMove(rt, op, before, code, err) {
		return
	}
	i := m.taskIndex(m.questions[qi].TaskID)
	if moves && got.Task.Status != want || !moves && got.Task.Status != m.tasks[i].Status {
		rt.Fatalf("%s moved %s to %s; want %s (moves: %v)", op, m.tasks[i].Key, got.Task.Status, want, moves)
	}
	if want == domain.StatusInProgress {
		a, err := m.h.Store.Attempt(context.Background(), *got.Task.CurrentAttemptID)
		if err != nil || a.State != domain.AttemptRunning || a.LeaseExpiresAt == nil {
			rt.Fatalf("%s took the task back to work; its attempt is %+v (error %v), want running with a lease (CL-7)", op, a, err)
		}
	}
	m.questionWritten(rt, before, op, i, got.Task)
	m.questions[qi] = m.storedQuestion(rt, m.questions[qi].ID)
}

// expectEnd says whether closing question qi ends its task's wait, and where the task goes (T-13).
func (m *model) expectEnd(rt *rapid.T, op string, qi int) (bool, domain.Status) {
	q := m.questions[qi]
	t := m.tasks[m.taskIndex(q.TaskID)]
	if q.State != domain.QuestionOpen || !q.Blocking || t.Status != domain.StatusNeedsOwner ||
		(domain.ApprovalPending(&t) && *t.StatusReason == domain.ReasonApproval) ||
		m.openBlocking(t.ID) > 1 {
		return false, ""
	}
	f := m.readyFacts(t)
	f.OpenBlockingQuestions = 0
	step, err := domain.Transit(&t, domain.Move{Op: op, Facts: f})
	if err != nil {
		rt.Fatalf("the model: %s of %s: %v", op, t.Key, err)
	}
	return true, step.To
}

// questionWritten holds an accepted question call to its events: the task's when it moved (at its
// next version), then the question's; the model takes the task as answered. A question call that
// moves the task changes its status, so the status tells whether it moved.
func (m *model) questionWritten(rt *rapid.T, before written, op string, i int, got domain.Task) {
	was, n := m.tasks[i], int64(1)
	moved := got.Status != was.Status
	if moved {
		n = 2
		m.events = append(m.events, modelEvent{task: was.ID, action: op, entity: domain.EntityTask})
	}
	m.events = append(m.events, modelEvent{task: was.ID, action: op, entity: domain.EntityQuestion})
	after := m.written()
	version := was.Version
	if moved {
		version++
	}
	if after.events != before.events+n || after.signals != before.signals+n || after.tasks != before.tasks ||
		got.Version != version || got.LastEventSeq != int64(len(m.events)) {
		rt.Fatalf("%s wrote %d events and answered version %d, last_event_seq %d; want %d events, version %d, seq %d",
			op, after.events-before.events, got.Version, got.LastEventSeq, n, version, len(m.events))
	}
	m.tasks[i] = got
}

// withdrawnOnClose holds a close or drop of task i to the question events after its own (Q-7): the
// task's open blocking questions are withdrawn. It returns their events.
func (m *model) withdrawnOnClose(rt *rapid.T, op string, i int) []modelEvent {
	var events []modelEvent
	for qi, q := range m.questions {
		if q.TaskID == m.tasks[i].ID && q.State == domain.QuestionOpen && q.Blocking {
			m.questions[qi] = m.storedQuestion(rt, q.ID)
			if m.questions[qi].State != domain.QuestionWithdrawn {
				rt.Fatalf("%s left blocking question %d open (Q-7)", op, q.Number)
			}
			events = append(events, modelEvent{task: q.TaskID, action: op, entity: domain.EntityQuestion})
		}
	}
	return events
}

func (m *model) questionList(rt *rapid.T) {
	c := caller(rt)
	before := m.written()
	got, err := m.h.ListQuestions(context.Background(), c, ops.QuestionList{})
	m.nothingWritten(rt, before, ops.OpQuestionList)
	if code := m.admits(rt, c, domain.CapRead); code != "" {
		refusedWith(rt, ops.OpQuestionList, err, code)
		return
	}
	open := 0
	for _, q := range m.questions {
		if q.State == domain.QuestionOpen {
			open++
		}
	}
	if err != nil || len(got.Questions) != min(open, domain.PageDefault) || got.More != (open > domain.PageDefault) {
		rt.Fatalf("question.list answered %d (more %v, error %v); the model holds %d open", len(got.Questions), got.More, err, open)
	}
}

// openBlocking counts the model's open blocking questions on a task (the ready rule's item 3).
func (m *model) openBlocking(task uuid.UUID) int {
	n := 0
	for _, q := range m.questions {
		if q.TaskID == task && q.State == domain.QuestionOpen && q.Blocking {
			n++
		}
	}
	return n
}

// drawQuestion is a question asked, by index and by id or key, or now and then one that is not there.
func (m *model) drawQuestion(rt *rapid.T) (int, string) {
	if len(m.questions) == 0 || sometimes(rt, 8, "an unknown question") {
		return -1, "Q-404"
	}
	qi := rapid.IntRange(0, len(m.questions)-1).Draw(rt, "question")
	if rapid.Bool().Draw(rt, "by key") {
		return qi, domain.QuestionKey(m.questions[qi].Number)
	}
	return qi, m.questions[qi].ID.String()
}

func (m *model) storedQuestion(rt *rapid.T, id uuid.UUID) domain.Question {
	q, err := m.h.Store.Question(context.Background(), id)
	if err != nil {
		rt.Fatalf("question %s: %v", id, err)
	}
	return q
}
