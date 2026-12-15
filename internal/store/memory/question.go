package memory

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var _ ops.QuestionStore = (*Store)(nil)

// NextQuestionNumber takes the next number of the questions' sequence, outside the rows, so a unit
// that rolls back leaves a gap (as a database sequence).
func (s *Store) NextQuestionNumber(_ context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.questionNumber++
	return s.questionNumber, nil
}

// InsertQuestion keeps q; a second question with its id or its number is refused.
func (s *Store) InsertQuestion(_ context.Context, q domain.Question) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.rows.questions, func(k domain.Question) bool { return k.ID == q.ID || k.Number == q.Number }) {
		return ErrDuplicate
	}
	q.Key, q.Options = "", slices.Clone(q.Options)
	s.rows.questions = append(s.rows.questions, q)
	return nil
}

// Question returns the question with id, or ops.ErrNotFound.
func (s *Store) Question(_ context.Context, id uuid.UUID) (domain.Question, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.rows.questions, func(q domain.Question) bool { return q.ID == id }); i >= 0 {
		return s.rows.questions[i], nil
	}
	return domain.Question{}, ops.ErrNotFound
}

// QuestionIDByNumber returns the id of the question with number n, or ops.ErrNotFound.
func (s *Store) QuestionIDByNumber(_ context.Context, n int64) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.rows.questions, func(q domain.Question) bool { return q.Number == n }); i >= 0 {
		return s.rows.questions[i].ID, nil
	}
	return uuid.Nil, ops.ErrNotFound
}

// UpdateQuestion writes what an answer or a withdrawal changes over the kept question with its id.
func (s *Store) UpdateQuestion(_ context.Context, q domain.Question) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.rows.questions, func(k domain.Question) bool { return k.ID == q.ID })
	if i < 0 {
		return ops.ErrNotFound
	}
	was := s.rows.questions[i]
	was.State, was.Answer, was.ChosenOption, was.AnsweredBy, was.AnsweredOnBehalfOf = q.State, q.Answer, q.ChosenOption, q.AnsweredBy, q.AnsweredOnBehalfOf
	was.AnsweredAt, was.AnswerRevision, was.WithdrawnNote, was.ClosedAt = q.AnsweredAt, q.AnswerRevision, q.WithdrawnNote, q.ClosedAt
	s.rows.questions = slices.Clone(s.rows.questions) // the unit's saved copy shares the old array
	s.rows.questions[i] = was
	return nil
}

// TaskQuestions returns one task's questions by number.
func (s *Store) TaskQuestions(_ context.Context, task uuid.UUID) ([]domain.Question, error) {
	return s.questions(func(q domain.Question) bool { return q.TaskID == task }, -1), nil
}

// ListQuestions returns at most q.Limit questions that q.Filter keeps, by number, after q.After.
func (s *Store) ListQuestions(_ context.Context, q ops.QuestionQuery) ([]domain.Question, error) {
	return s.questions(func(k domain.Question) bool { return k.Number > q.After && q.Filter.Keeps(&k) }, q.Limit), nil
}

// questions are the kept questions keep holds, by number, at most limit (all when limit < 0).
func (s *Store) questions(keep func(domain.Question) bool, limit int) []domain.Question {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Question{}
	for _, q := range s.rows.questions {
		if keep(q) {
			out = append(out, q)
		}
	}
	slices.SortFunc(out, func(a, b domain.Question) int { return int(a.Number - b.Number) })
	if limit >= 0 {
		out = out[:min(len(out), limit)]
	}
	return out
}
