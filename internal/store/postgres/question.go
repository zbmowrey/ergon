package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.QuestionStore = (*Store)(nil)

// NextQuestionNumber takes the next number of the sequence question_number.
func (s *Store) NextQuestionNumber(ctx context.Context) (int64, error) {
	return s.q(ctx).NextQuestionNumber(ctx)
}

// InsertQuestion stores the question row.
func (s *Store) InsertQuestion(ctx context.Context, q domain.Question) error {
	return s.q(ctx).InsertQuestion(ctx, sqlcdb.InsertQuestionParams(questionRow(q)))
}

// Question reads one question by its id, or returns ops.ErrNotFound.
func (s *Store) Question(ctx context.Context, id uuid.UUID) (domain.Question, error) {
	r, err := s.q(ctx).GetQuestion(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Question{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Question{}, err
	}
	return questionOf(r)
}

// QuestionIDByNumber finds a question's id by its number.
func (s *Store) QuestionIDByNumber(ctx context.Context, n int64) (uuid.UUID, error) {
	return found(s.q(ctx).QuestionIDByNumber(ctx, n))
}

// UpdateQuestion writes the columns an answer or a withdrawal changes.
func (s *Store) UpdateQuestion(ctx context.Context, q domain.Question) error {
	r := questionRow(q)
	return s.q(ctx).UpdateQuestion(ctx, sqlcdb.UpdateQuestionParams{
		ID: r.ID, State: r.State, Answer: r.Answer, ChosenOption: r.ChosenOption, AnsweredBy: r.AnsweredBy,
		AnsweredOnBehalfOf: r.AnsweredOnBehalfOf, AnsweredAt: r.AnsweredAt, AnswerRevision: r.AnswerRevision,
		WithdrawnNote: r.WithdrawnNote, ClosedAt: r.ClosedAt,
	})
}

// TaskQuestions reads one task's questions by number.
func (s *Store) TaskQuestions(ctx context.Context, task uuid.UUID) ([]domain.Question, error) {
	return questions(s.q(ctx).ListTaskQuestions(ctx, task))
}

// ListQuestions reads a page of questions in one statement.
func (s *Store) ListQuestions(ctx context.Context, q ops.QuestionQuery) ([]domain.Question, error) {
	states := q.Filter.States
	if len(states) == 0 {
		states = []domain.QuestionState{domain.QuestionOpen}
	}
	names := make([]string, 0, len(states))
	for _, st := range states {
		names = append(names, string(st))
	}
	p := sqlcdb.ListQuestionsParams{States: strings.Join(names, ","), AfterNumber: q.After, RowLimit: rowLimit(q.Limit)}
	if len(q.Filter.Tasks) > 0 {
		ids := make([]string, 0, len(q.Filter.Tasks))
		for _, id := range q.Filter.Tasks {
			ids = append(ids, id.String())
		}
		p.Tasks = sql.NullString{String: strings.Join(ids, ","), Valid: true}
	}
	if q.Filter.Blocking != nil {
		p.Blocking = sql.NullBool{Bool: *q.Filter.Blocking, Valid: true}
	}
	return questions(s.q(ctx).ListQuestions(ctx, p))
}

func questions(rows []sqlcdb.Question, err error) ([]domain.Question, error) {
	if err != nil {
		return nil, err
	}
	out := make([]domain.Question, 0, len(rows))
	for _, r := range rows {
		q, err := questionOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, nil
}

func questionRow(q domain.Question) sqlcdb.Question {
	opts, _ := json.Marshal(q.Options) //nolint:errchkjson // plain strings always encode; nil is JSON null
	return sqlcdb.Question{
		ID: q.ID, Number: q.Number, TaskID: q.TaskID, AttemptID: nuuid(q.AttemptID), AskedBy: q.AskedBy, Body: q.Body,
		Options: opts, Recommendation: nstr(q.Recommendation), Blocking: q.Blocking, State: string(q.State),
		Answer: nstr(q.Answer), ChosenOption: nstr(q.ChosenOption), AnsweredBy: nuuid(q.AnsweredBy),
		AnsweredOnBehalfOf: nuuid(q.AnsweredOnBehalfOf), AnsweredAt: ntime(q.AnsweredAt), AnswerRevision: q.AnswerRevision,
		WithdrawnNote: nstr(q.WithdrawnNote), CreatedAt: q.CreatedAt, ClosedAt: ntime(q.ClosedAt), Risky: q.Risky,
	}
}

func questionOf(r sqlcdb.Question) (domain.Question, error) {
	var opts []domain.QuestionOption
	if err := json.Unmarshal(r.Options, &opts); err != nil {
		return domain.Question{}, err
	}
	return domain.Question{
		ID: r.ID, Number: r.Number, TaskID: r.TaskID, AttemptID: puuid(r.AttemptID), AskedBy: r.AskedBy, Body: r.Body,
		Options: opts, Recommendation: pstr[string](r.Recommendation), Blocking: r.Blocking, State: domain.QuestionState(r.State),
		Answer: pstr[string](r.Answer), ChosenOption: pstr[string](r.ChosenOption), AnsweredBy: puuid(r.AnsweredBy),
		AnsweredOnBehalfOf: puuid(r.AnsweredOnBehalfOf), AnsweredAt: ptime(r.AnsweredAt), AnswerRevision: r.AnswerRevision,
		WithdrawnNote: pstr[string](r.WithdrawnNote), CreatedAt: r.CreatedAt.UTC(), ClosedAt: ptime(r.ClosedAt), Risky: r.Risky,
	}, nil
}
