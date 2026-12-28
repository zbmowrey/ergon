package transport

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The names question.list's query and a question's JSON share.
const fieldBlocking, fieldState, valueTrue, mustBeWhole = "blocking", "state", "true", "must be a whole number"

// QuestionJSON is a question as 04's Question (02#11): its key (Q-17), the actors by handle and its
// task's last_event_seq.
func QuestionJSON(v ops.QuestionView) map[string]any {
	q := v.Question
	var opts any
	if q.Options != nil {
		list := make([]map[string]any, 0, len(q.Options))
		for _, o := range q.Options {
			list = append(list, map[string]any{fieldKey: o.Key, "label": o.Label, "detail": orNil(o.Detail)})
		}
		opts = list
	}
	return map[string]any{
		"id": q.ID.String(), fieldNumber: q.Number, fieldKey: domain.QuestionKey(q.Number), fieldTaskID: q.TaskID.String(),
		fieldAttemptID: orNil(q.AttemptID), "asked_by": v.AskedBy, fieldBody: q.Body, "options": opts,
		"recommendation": orNil(q.Recommendation), fieldBlocking: q.Blocking, fieldState: string(q.State), "answer": orNil(q.Answer),
		"chosen_option": orNil(q.ChosenOption), "answered_by": orNil(v.AnsweredBy), "answered_on_behalf_of": orNil(v.AnsweredOnBehalfOf),
		"answered_at": orNil(q.AnsweredAt), "answer_revision": q.AnswerRevision, "withdrawn_note": orNil(q.WithdrawnNote),
		fieldCreatedAt: wire(q.CreatedAt), "closed_at": orNil(q.ClosedAt), "last_event_seq": v.LastEventSeq, "risky": q.Risky,
	}
}

// DecodeQuestionAsk reads question.ask's arguments by name, the same on REST (the body, with the
// path's task) and MCP: body, options, recommendation, blocking, risky, attempt and reason.
func DecodeQuestionAsk(task string, raw map[string]json.RawMessage) (ops.QuestionAsk, string, error) {
	in := ops.QuestionAsk{Task: task}
	err := decodeEach(ops.OpQuestionAsk+" takes body, options, recommendation, blocking, risky, attempt and reason", raw, map[string]any{
		fieldBody: &in.Question.Body, "options": &in.Question.Options, "recommendation": &in.Question.Recommendation,
		fieldBlocking: &in.Question.Blocking, "risky": &in.Question.Risky, fieldAttempt: &in.Attempt, fieldReason: &in.Reason,
	})
	return in, "", err
}

// DecodeQuestionAnswer reads question.answer's arguments beside the question: answer, chosen_option,
// revision, reason and on_behalf_of, which it returns for the caller record (A-3).
func DecodeQuestionAnswer(question string, raw map[string]json.RawMessage) (ops.QuestionAnswer, string, error) {
	in := ops.QuestionAnswer{Question: question}
	var behalf *string
	err := decodeEach(ops.OpQuestionAnswer+" takes answer, expected_version, chosen_option, revision, reason and on_behalf_of", raw, map[string]any{
		domain.FieldExpectedVersion: &in.ExpectedVersion, "answer": &in.Answer, "chosen_option": &in.ChosenOption, "revision": &in.Revision, fieldReason: &in.Reason, fieldOnBehalfOf: &behalf,
	})
	if err != nil || behalf == nil {
		return in, "", err
	}
	return in, *behalf, nil
}

// DecodeQuestionWithdraw reads question.withdraw's arguments beside the question: note and reason.
func DecodeQuestionWithdraw(question string, raw map[string]json.RawMessage) (ops.QuestionWithdraw, string, error) {
	in := ops.QuestionWithdraw{Question: question}
	err := decodeEach(ops.OpQuestionWithdraw+" takes note and reason", raw, map[string]any{"note": &in.Note, fieldReason: &in.Reason})
	return in, "", err
}

// decodeEach reads each member of raw into its destination by name; a name not there, or a value of
// the wrong type, is a field problem. null leaves a destination as it was.
func decodeEach(takes string, raw map[string]json.RawMessage, into map[string]any) error {
	var bad []domain.FieldProblem
	for name, v := range raw {
		dest, known := into[name]
		switch {
		case !known:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: takes})
		case string(v) == "null":
		case json.Unmarshal(v, dest) != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "is not of the argument's type"})
		}
	}
	return refusal(bad)
}

// ParseQuestionList reads question.list's query on REST: state and task (repeated or with commas),
// blocking, limit and cursor.
func ParseQuestionList(q url.Values) (ops.QuestionList, *ParamError) {
	in := ops.QuestionList{Cursor: q.Get(argCursor)}
	for _, v := range q[fieldState] {
		in.States = append(in.States, strings.Split(v, ",")...)
	}
	for _, v := range q["task"] {
		in.Tasks = append(in.Tasks, strings.Split(v, ",")...)
	}
	switch q.Get(fieldBlocking) {
	case "":
	case valueTrue, "false":
		in.Blocking = new(q.Get(fieldBlocking) == valueTrue)
	default:
		return in, &ParamError{Name: fieldBlocking, Code: domain.FieldWrongType, Problem: mustBeBool}
	}
	if s := q.Get(argLimit); s != "" {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return in, &ParamError{Name: argLimit, Code: domain.FieldWrongType, Problem: mustBeWhole}
		}
		in.Limit = int(n)
	}
	for name := range q {
		switch name {
		case fieldState, "task", fieldBlocking, argLimit, argCursor:
		default:
			return in, &ParamError{Name: name, Code: domain.FieldUnknown, Problem: "is not an argument of question.list"}
		}
	}
	return in, nil
}

// QuestionPageJSON is question.list's answer: the questions and next_cursor (the last one's number)
// when more follow.
func QuestionPageJSON(p ops.QuestionPage) map[string]any {
	items := make([]map[string]any, 0, len(p.Questions))
	for _, v := range p.Questions {
		items = append(items, QuestionJSON(v))
	}
	var next any
	if p.More {
		next = strconv.FormatInt(p.Questions[len(p.Questions)-1].Question.Number, 10)
	}
	return map[string]any{"items": items, "next_cursor": next}
}
