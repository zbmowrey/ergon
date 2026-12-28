package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// The question operations' refusals and store failures beside what the acceptance tests and the
// property model reach (W4-06).

var askers = [2]domain.Caller{{ActorID: harness.Agent(0).ID}, {ActorID: harness.Agent(1).ID}}

// questionCore is a core with ERG-1 ready in the lane any and claimed by agent-0, and ERG-2 in the
// inbox; it returns the attempt's id.
func questionCore(t *testing.T, change ...func(*ops.Ports)) (harness.Core, string) {
	t.Helper()
	h := harness.NewCore(t, change...)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, askers[0], ops.TaskInput{Fields: domain.Input{"title": "asks", "goal": "g", "lane": "any"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReadyTask(ctx, askers[0], ops.TaskReady{Task: "ERG-1"}); err != nil {
		t.Fatal(err)
	}
	got, err := h.ClaimTask(ctx, askers[0], ops.QueueClaim{Task: new("ERG-1")})
	if err == nil {
		_, err = h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "inbox"}})
	}
	if err != nil {
		t.Fatal(err)
	}
	return h, got.Attempt.Attempt.ID.String()
}

func ask(h harness.Core, c domain.Caller, attempt *string, blocking bool) (ops.QuestionResult, error) {
	return h.AskQuestion(context.Background(), c, ops.QuestionAsk{
		Task: "ERG-1", Attempt: attempt, Question: domain.QuestionInput{Body: new("Which way?"), Blocking: new(blocking)},
	})
}

func wantCode(t *testing.T, what string, err error, code domain.Code) {
	t.Helper()
	if r, ok := domain.RefusalOf(err); !ok || r.Code != code {
		t.Errorf("%s: %v; want %s", what, err, code)
	}
}

// An attempt a question names must be the asker's open attempt on the task.
func TestAQuestionNamesOnlyTheAskersOpenAttempt(t *testing.T) {
	h, attempt := questionCore(t)
	_, err := ask(h, askers[0], new("nope"), false)
	wantCode(t, "a malformed attempt", err, domain.CodeValidationFailed)
	_, err = ask(h, askers[0], new(uuid.Must(uuid.NewV7()).String()), false)
	wantCode(t, "an unknown attempt", err, domain.CodeNotFound)
	_, err = ask(h, askers[1], &attempt, false)
	wantCode(t, "someone else's attempt", err, domain.CodeForbidden)
	got, err := ask(h, askers[0], &attempt, false)
	if err != nil || got.Question.Question.AttemptID == nil {
		t.Errorf("the asker's own attempt: %+v %v", got.Question, err)
	}
	if _, err = h.ReleaseAttempt(context.Background(), askers[0], ops.AttemptRelease{Attempt: attempt, Reason: new("done")}); err != nil {
		t.Fatal(err)
	}
	_, err = ask(h, askers[0], &attempt, false)
	wantCode(t, "an ended attempt", err, domain.CodeAttemptEnded)
}

// A task waiting for an answer has no approval to decide (W4-06d); someone else ends the waiting
// attempt only with force.
func TestAWaitingTaskRefusesADecisionAndAnUnforcedRelease(t *testing.T) {
	h, attempt := questionCore(t)
	ctx := context.Background()
	asked, err := ask(h, askers[0], nil, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.DecideApproval(ctx, owner, ops.TaskDecideApproval{Task: "ERG-1", ExpectedVersion: &asked.Task.Version, Decision: ops.DecisionApproved})
	wantCode(t, "an approval of a task that waits for an answer", err, domain.CodeInvalidTransition)
	_, err = h.ReleaseAttempt(ctx, askers[1], ops.AttemptRelease{Attempt: attempt, Reason: new("mine now")})
	wantCode(t, "someone else's release", err, domain.CodeTaskHeld)
	got, err := h.ReleaseAttempt(ctx, owner, ops.AttemptRelease{Attempt: attempt, Reason: new("stuck"), Force: true})
	if err != nil || got.Attempt.Attempt.Outcome == nil || *got.Attempt.Attempt.Outcome != domain.OutcomeCancelled || got.Task.Status != domain.StatusNeedsOwner {
		t.Errorf("a forced release: %+v %v", got, err)
	}
	with, err := h.GetTaskWith(ctx, owner, "ERG-1", []string{ops.IncludeQuestions})
	if err != nil || len(with.Questions) != 1 {
		t.Errorf("task.get with questions: %+v %v", with.Questions, err)
	}
}

// Answers and withdrawals of a question that is closed, unknown or named badly are refused.
func TestAClosedOrUnknownQuestionIsRefused(t *testing.T) {
	h, _ := questionCore(t)
	ctx := context.Background()
	first, _ := ask(h, askers[0], nil, false)
	second, _ := ask(h, askers[0], nil, false)
	one, two := first.Question.Question.ID.String(), domain.QuestionKey(second.Question.Question.Number)
	if _, err := h.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: one, Answer: new("yes")}); err != nil {
		t.Fatal(err)
	}
	_, err := h.WithdrawQuestion(ctx, askers[0], ops.QuestionWithdraw{Question: one, Note: new("moot")})
	wantCode(t, "an answered question withdrawn", err, domain.CodeQuestionClosed)
	_, err = h.WithdrawQuestion(ctx, askers[0], ops.QuestionWithdraw{Question: two})
	wantCode(t, "a withdrawal with no note", err, domain.CodeValidationFailed)
	_, err = h.WithdrawQuestion(ctx, askers[0], ops.QuestionWithdraw{Question: two, Note: new(" ")})
	wantCode(t, "a withdrawal with a blank note", err, domain.CodeValidationFailed)
	if _, err = h.WithdrawQuestion(ctx, askers[0], ops.QuestionWithdraw{Question: two, Note: new("moot")}); err != nil {
		t.Fatal(err)
	}
	_, err = h.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: two, Answer: new("late")})
	wantCode(t, "a withdrawn question answered", err, domain.CodeQuestionClosed)
	for _, ref := range []string{"nope", "Q-404", uuid.Must(uuid.NewV7()).String()} {
		_, err = h.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: ref, Answer: new("yes")})
		wantCode(t, "question "+ref, err, domain.CodeNotFound)
	}
}

// question.list refuses a state, a task or a cursor it does not know, and pages by number.
func TestQuestionListFiltersAndPages(t *testing.T) {
	h, _ := questionCore(t)
	ctx := context.Background()
	for range 2 {
		if _, err := ask(h, askers[0], nil, false); err != nil {
			t.Fatal(err)
		}
	}
	for what, in := range map[string]ops.QuestionList{
		"a state": {States: []string{"nope"}}, "a cursor": {Cursor: "x"}, "a task": {Tasks: []string{"ERG-404"}},
	} {
		_, err := h.ListQuestions(ctx, owner, in)
		if r, ok := domain.RefusalOf(err); !ok || (r.Code != domain.CodeValidationFailed && r.Code != domain.CodeNotFound) {
			t.Errorf("%s it does not know: %v", what, err)
		}
	}
	page, err := h.ListQuestions(ctx, owner, ops.QuestionList{Tasks: []string{"ERG-1"}, Limit: 1})
	if err != nil || len(page.Questions) != 1 || !page.More {
		t.Fatalf("the first page: %+v %v", page, err)
	}
	next, err := h.ListQuestions(ctx, owner, ops.QuestionList{Limit: 1, Cursor: "1"})
	if err != nil || len(next.Questions) != 1 || next.More || next.Questions[0].Question.Number != 2 {
		t.Errorf("the next page: %+v %v", next, err)
	}
}

// brokenQuestions is the memory store with the method *fail names failing, once it is set.
type brokenQuestions struct {
	*memory.Store
	fail *string
}

func (b brokenQuestions) err(name string) error {
	if *b.fail == name {
		return errBroken
	}
	return nil
}

func (b brokenQuestions) NextQuestionNumber(ctx context.Context) (int64, error) {
	if err := b.err("NextQuestionNumber"); err != nil {
		return 0, err
	}
	return b.Store.NextQuestionNumber(ctx)
}

func (b brokenQuestions) InsertQuestion(ctx context.Context, q domain.Question) error {
	return errors.Join(b.err("InsertQuestion"), b.Store.InsertQuestion(ctx, q))
}

func (b brokenQuestions) UpdateQuestion(ctx context.Context, q domain.Question) error {
	return errors.Join(b.err("UpdateQuestion"), b.Store.UpdateQuestion(ctx, q))
}

func (b brokenQuestions) Question(ctx context.Context, id uuid.UUID) (domain.Question, error) {
	if err := b.err("Question"); err != nil {
		return domain.Question{}, err
	}
	return b.Store.Question(ctx, id)
}

func (b brokenQuestions) QuestionIDByNumber(ctx context.Context, n int64) (uuid.UUID, error) {
	if err := b.err("QuestionIDByNumber"); err != nil {
		return uuid.Nil, err
	}
	return b.Store.QuestionIDByNumber(ctx, n)
}

func (b brokenQuestions) TaskQuestions(ctx context.Context, task uuid.UUID) ([]domain.Question, error) {
	if err := b.err("TaskQuestions"); err != nil {
		return nil, err
	}
	return b.Store.TaskQuestions(ctx, task)
}

func (b brokenQuestions) ListQuestions(ctx context.Context, q ops.QuestionQuery) ([]domain.Question, error) {
	if err := b.err("ListQuestions"); err != nil {
		return nil, err
	}
	return b.Store.ListQuestions(ctx, q)
}

func (b brokenQuestions) Task(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	if err := b.err("Task"); err != nil {
		return domain.Task{}, err
	}
	return b.Store.Task(ctx, id)
}

func (b brokenQuestions) UpdateTask(ctx context.Context, t domain.Task) error {
	return errors.Join(b.err("UpdateTask"), b.Store.UpdateTask(ctx, t))
}

func (b brokenQuestions) Attempt(ctx context.Context, id uuid.UUID) (domain.Attempt, error) {
	if err := b.err("Attempt"); err != nil {
		return domain.Attempt{}, err
	}
	return b.Store.Attempt(ctx, id)
}

func (b brokenQuestions) UpdateAttempt(ctx context.Context, a domain.Attempt) error {
	return errors.Join(b.err("UpdateAttempt"), b.Store.UpdateAttempt(ctx, a))
}

func (b brokenQuestions) Events(ctx context.Context, q ops.EventQuery) ([]domain.Event, error) {
	if err := b.err("Events"); err != nil {
		return nil, err
	}
	return b.Store.Events(ctx, q)
}

// A store failure inside a question call is the call's error (PL-5) and writes no event.
func TestAQuestionStoreFailureIsTheCallsError(t *testing.T) {
	asked := func(h harness.Core, _ string) error { _, err := ask(h, askers[0], nil, true); return err }
	answered := func(by func(ops.QuestionResult) string) func(harness.Core, string) error {
		return func(h harness.Core, _ string) error {
			_, err := h.AnswerQuestion(context.Background(), owner, ops.QuestionAnswer{Question: by(waiting), Answer: new("yes")})
			return err
		}
	}
	byID := func(q ops.QuestionResult) string { return q.Question.Question.ID.String() }
	byKey := func(q ops.QuestionResult) string { return domain.QuestionKey(q.Question.Question.Number) }
	released := func(h harness.Core, attempt string) error {
		_, err := h.ReleaseAttempt(context.Background(), askers[0], ops.AttemptRelease{Attempt: attempt, Reason: new("later")})
		return err
	}
	for _, c := range []struct {
		method string
		ask    bool // ask a blocking question first, as agent-0
		call   func(harness.Core, string) error
	}{
		{"NextQuestionNumber", false, asked},
		{"InsertQuestion", false, asked},
		{"Attempt", false, asked},
		{"UpdateAttempt", false, asked},
		{"UpdateTask", false, asked},
		{"UpdateQuestion", true, answered(byID)},
		{"Question", true, answered(byID)},
		{"QuestionIDByNumber", true, answered(byKey)},
		{"TaskQuestions", true, answered(byID)},
		{"Attempt", true, answered(byID)},
		{"UpdateAttempt", true, released},
		{"UpdateTask", true, released},
		{"ListQuestions", true, func(h harness.Core, _ string) error {
			_, err := h.ListQuestions(context.Background(), owner, ops.QuestionList{})
			return err
		}},
		{"Task", true, func(h harness.Core, _ string) error {
			_, err := h.ListQuestions(context.Background(), owner, ops.QuestionList{})
			return err
		}},
		{"TaskQuestions", true, func(h harness.Core, _ string) error {
			_, err := h.GetTaskWith(context.Background(), owner, "ERG-1", []string{ops.IncludeQuestions})
			return err
		}},
		{"TaskQuestions", false, func(h harness.Core, _ string) error {
			_, err := h.CloseTask(context.Background(), owner, ops.TaskClose{Task: "ERG-2", Reason: new("done")})
			return err
		}},
		{"Events", false, func(h harness.Core, attempt string) error {
			_, err := h.Heartbeat(context.Background(), askers[0], ops.AttemptCall{Attempt: attempt})
			return err
		}},
	} {
		t.Run(c.method, func(t *testing.T) {
			fail := ""
			h, attempt := questionCore(t, func(p *ops.Ports) {
				store, _ := p.Tasks.(*memory.Store)
				b := brokenQuestions{Store: store, fail: &fail}
				p.Questions, p.Tasks, p.Attempts, p.Events = b, b, b, b
			})
			if c.ask {
				var err error
				if waiting, err = ask(h, askers[0], nil, true); err != nil {
					t.Fatal(err)
				}
			}
			ctx := context.Background()
			before, _ := h.Store.HighWaterSeq(ctx)
			fail = c.method
			if err := c.call(h, attempt); !errors.Is(err, errBroken) {
				t.Errorf("%v; want the store's failure", err)
			}
			if after, _ := h.Store.HighWaterSeq(ctx); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}

// waiting is the question the last store-failure case asked.
var waiting ops.QuestionResult

// The bundle names whom a relayed answer was given for, as question.get does (04#8, A-3).
func TestTheBundleNamesWhomARelayedAnswerIsFor(t *testing.T) {
	h, _ := questionCore(t)
	ctx := context.Background()
	saved, err := h.SaveActor(ctx, ownerOnUI, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "conductor", DisplayName: "Conductor", Kind: domain.ActorAgent, AgentKind: new("claude-code"),
		Capabilities: []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapRelay},
	}})
	if err != nil {
		t.Fatal(err)
	}
	asked, _ := ask(h, askers[0], nil, false)
	conductor := domain.Caller{ActorID: saved.Actor.ID, Surface: domain.SurfaceMCP, OnBehalfOf: domain.OwnerHandle}
	if _, err = h.AnswerQuestion(ctx, conductor, ops.QuestionAnswer{Question: asked.Question.Question.ID.String(), Answer: new("yes")}); err != nil {
		t.Fatal(err)
	}
	got, err := h.ReadBundle(ctx, owner, ops.TaskBundle{Task: "ERG-1"})
	if err != nil || len(got.Bundle.Questions) != 1 {
		t.Fatalf("bundle: %+v %v", got.Bundle.Questions, err)
	}
	q := got.Bundle.Questions[0]
	if q.AnsweredBy == nil || *q.AnsweredBy != "conductor" || q.AnsweredOnBehalfOf == nil || *q.AnsweredOnBehalfOf != domain.OwnerHandle {
		t.Errorf("answered by %v on behalf of %v, want conductor on behalf of the owner", q.AnsweredBy, q.AnsweredOnBehalfOf)
	}
}
