package storetest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var questionCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"AQuestionRoundTripsAndItsAnswerIsWritten", questionRoundTrip},
	{"QuestionsAreListedByTheirFilters", questionList},
	{"AFullQuestionPageTellsOfTheNext", questionFullPage},
}

func newQuestion(t *testing.T, s Subject, task domain.Task, blocking bool) domain.Question {
	t.Helper()
	n, err := s.Questions.NextQuestionNumber(context.Background())
	if err != nil {
		t.Fatalf("NextQuestionNumber: %v", err)
	}
	return domain.Question{
		ID: uuid.Must(uuid.NewV7()), Number: n, TaskID: task.ID, AskedBy: domain.OwnerActorID(), Body: "Which way?",
		Blocking: blocking, State: domain.QuestionOpen, CreatedAt: at,
	}
}

func insertQuestions(t *testing.T, s Subject, tasks []domain.Task, qs ...domain.Question) error {
	t.Helper()
	return unit(t, s, func(ctx context.Context) error {
		for _, tk := range tasks {
			if err := s.Tasks.InsertTask(ctx, tk); err != nil {
				return err
			}
		}
		for _, q := range qs {
			if err := s.Questions.InsertQuestion(ctx, q); err != nil {
				return err
			}
		}
		return nil
	})
}

func questionRoundTrip(t *testing.T, s Subject) {
	ctx := context.Background()
	task := newTask(t, 1, domain.Input{})
	q := newQuestion(t, s, task, true)
	q.Options = []domain.QuestionOption{{Key: "a", Label: "A", Detail: new("the first")}, {Key: "b", Label: "B"}}
	q.Recommendation = new("a, because")
	plain := newQuestion(t, s, task, false)
	if plain.Number <= q.Number {
		t.Errorf("numbers do not go up: %d then %d", q.Number, plain.Number)
	}
	if err := insertQuestions(t, s, []domain.Task{task}, q, plain); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := insertQuestions(t, s, nil, q); err == nil {
		t.Error("a second question with the same id and number was kept")
	}
	for _, want := range []domain.Question{q, plain} {
		if got, err := s.Questions.Question(ctx, want.ID); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Question:\n got %+v %v\nwant %+v", got, err, want)
		}
	}
	if _, err := s.Questions.Question(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("an unknown question: %v", err)
	}
	if id, err := s.Questions.QuestionIDByNumber(ctx, q.Number); err != nil || id != q.ID {
		t.Errorf("QuestionIDByNumber: %v %v", id, err)
	}
	if _, err := s.Questions.QuestionIDByNumber(ctx, plain.Number+100); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("an unknown number: %v", err)
	}
	answered := q
	answered.Answered("b, please", new("b"), domain.OwnerActorID(), new(domain.OwnerActorID()), at.Add(time.Minute))
	withdrawn := plain
	withdrawn.Withdrawn(new("moot"), at.Add(time.Minute))
	err := unit(t, s, func(ctx context.Context) error {
		return errors.Join(s.Questions.UpdateQuestion(ctx, answered), s.Questions.UpdateQuestion(ctx, withdrawn))
	})
	if err != nil {
		t.Fatalf("UpdateQuestion: %v", err)
	}
	if got, _ := s.Questions.TaskQuestions(ctx, task.ID); len(got) != 2 || !reflect.DeepEqual(got[0], answered) || !reflect.DeepEqual(got[1], withdrawn) {
		t.Errorf("TaskQuestions after the answer:\n got %+v\nwant %+v and %+v", got, answered, withdrawn)
	}
}

// questionFullPage: one question more than the largest page is given too when the core asks for a page
// and one more, which is how question.list knows that more follow.
func questionFullPage(t *testing.T, s Subject) {
	task := newTask(t, 1, domain.Input{})
	all := make([]domain.Question, domain.PageMax+1)
	for i := range all {
		all[i] = newQuestion(t, s, task, false)
	}
	if err := insertQuestions(t, s, []domain.Task{task}, all...); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := s.Questions.ListQuestions(context.Background(), ops.QuestionQuery{Limit: domain.PageMax + 1})
	if err != nil || !reflect.DeepEqual(got, all) {
		t.Errorf("ListQuestions: %d %v, want all %d in order", len(got), err, len(all))
	}
}

func questionList(t *testing.T, s Subject) {
	ctx := context.Background()
	one, two := newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{})
	a, b, c := newQuestion(t, s, one, true), newQuestion(t, s, two, false), newQuestion(t, s, two, true)
	c.Answered("yes", nil, domain.OwnerActorID(), nil, at)
	if err := insertQuestions(t, s, []domain.Task{one, two}, a, b, c); err != nil {
		t.Fatalf("insert: %v", err)
	}
	ids := func(qs []domain.Question, err error) []uuid.UUID {
		if err != nil {
			t.Fatalf("ListQuestions: %v", err)
		}
		out := []uuid.UUID{}
		for _, q := range qs {
			out = append(out, q.ID)
		}
		return out
	}
	list := func(f domain.QuestionFilter, after int64, limit int) []uuid.UUID {
		return ids(s.Questions.ListQuestions(ctx, ops.QuestionQuery{Filter: f, After: after, Limit: limit}))
	}
	for name, c := range map[string]struct {
		got, want []uuid.UUID
	}{
		"open by default": {list(domain.QuestionFilter{}, 0, 10), []uuid.UUID{a.ID, b.ID}},
		"answered":        {list(domain.QuestionFilter{States: []domain.QuestionState{domain.QuestionAnswered}}, 0, 10), []uuid.UUID{c.ID}},
		"every state":     {list(domain.QuestionFilter{States: []domain.QuestionState{domain.QuestionOpen, domain.QuestionAnswered}}, 0, 10), []uuid.UUID{a.ID, b.ID, c.ID}},
		"of a task":       {list(domain.QuestionFilter{Tasks: []uuid.UUID{two.ID}}, 0, 10), []uuid.UUID{b.ID}},
		"blocking":        {list(domain.QuestionFilter{Blocking: new(true)}, 0, 10), []uuid.UUID{a.ID}},
		"not blocking":    {list(domain.QuestionFilter{Blocking: new(false)}, 0, 10), []uuid.UUID{b.ID}},
		"after the first": {list(domain.QuestionFilter{}, a.Number, 10), []uuid.UUID{b.ID}},
		"one at most":     {list(domain.QuestionFilter{}, 0, 1), []uuid.UUID{a.ID}},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s: got %v, want %v", name, c.got, c.want)
		}
	}
}
