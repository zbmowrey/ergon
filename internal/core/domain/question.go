package domain

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The question operations (02#16.2, W4-06), by their catalogue names.
const (
	OpQuestionAsk      = "question.ask"
	OpQuestionAnswer   = "question.answer"
	OpQuestionWithdraw = "question.withdraw"
	OpQuestionList     = "question.list"
)

// QuestionState is a question's place in its life (02#5, question_state).
type QuestionState string

// The question states.
const (
	QuestionOpen      QuestionState = "open"
	QuestionAnswered  QuestionState = "answered"
	QuestionWithdrawn QuestionState = "withdrawn"
)

// The options of an approval question (C-10 criterion 5, 08#8): a worker's STATUS approval.
const (
	OptionApprove = "approve"
	OptionDecline = "decline"
)

// QuestionOption is one choice a question offers (02#11): its key, label and detail.
type QuestionOption struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Detail *string `json:"detail"`
}

// Question is what a Consumer or Producer needs the owner to decide (02#11). A nullable field is a
// pointer. Key is derived from Number (Q-<number>, RF-09) and not stored.
type Question struct {
	ID                 uuid.UUID
	Number             int64
	Key                string
	TaskID             uuid.UUID
	AttemptID          *uuid.UUID
	AskedBy            uuid.UUID
	Body               string
	Options            []QuestionOption
	Recommendation     *string
	Blocking           bool
	State              QuestionState
	Answer             *string
	ChosenOption       *string
	AnsweredBy         *uuid.UUID
	AnsweredOnBehalfOf *uuid.UUID
	AnsweredAt         *time.Time
	AnswerRevision     int64
	WithdrawnNote      *string
	CreatedAt          time.Time
	ClosedAt           *time.Time
	Risky              bool // the asker's mark; read it with NeedsPasskey, which counts approvals too
}

// QuestionKeyPrefix starts every question's key (RF-09).
const QuestionKeyPrefix = "Q-"

// QuestionKey is the key of the question with number n: Q-17 for 17.
func QuestionKey(n int64) string { return QuestionKeyPrefix + strconv.FormatInt(n, 10) }

// QuestionNumber reads a question key back to its number; false when s is not one.
func QuestionNumber(s string) (int64, bool) {
	rest, ok := strings.CutPrefix(strings.ToUpper(strings.TrimSpace(s)), QuestionKeyPrefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	return n, err == nil && n > 0
}

// The names of a question's fields, as the wire and the events carry them.
const (
	fieldOptions        = "options"
	fieldRecommendation = "recommendation"
	fieldBlocking       = "blocking"
	fieldState          = "state"
	fieldAnswer         = "answer"
	fieldChosenOption   = "chosen_option"
	fieldAnswerRevision = "answer_revision"
	fieldWithdrawnNote  = "withdrawn_note"
	fieldRisky          = "risky"
)

// QuestionInput is what question.ask takes of the question: the body (required), the options, the
// recommendation, whether it blocks (true when nil, 02#11) and whether it is risky (02#11.1).
type QuestionInput struct {
	Body           *string          `json:"body,omitempty"`
	Options        []QuestionOption `json:"options,omitempty"`
	Recommendation *string          `json:"recommendation,omitempty"`
	Blocking       *bool            `json:"blocking,omitempty"`
	Risky          bool             `json:"risky,omitempty"`
}

// CheckQuestion is the pure validation of question.ask's input (C-10 criterion 3): a body that is
// not empty and at most MarkdownMax bytes; at most OptionsMax options, each with a key and a label
// of one line, the keys different; a recommendation within MarkdownMax.
func CheckQuestion(in QuestionInput) error {
	var p problems
	p.add(fieldBody, questionText(in.Body, "is required: the exact question", "is empty: a question needs words"))
	if in.Recommendation != nil {
		p.add(fieldRecommendation, questionText(in.Recommendation, "", "is empty: leave it out when there is none"))
	}
	p.add(fieldOptions, optionsProblem(in.Options))
	return p.refusal("question")
}

// CheckAnswer is the pure validation of question.answer's words (Q-5): the owner's words, not
// empty, at most MarkdownMax bytes.
func CheckAnswer(answer, chosen *string) error {
	var p problems
	p.add(fieldAnswer, questionText(answer, "is required: the owner's words, verbatim", "is empty: an answer needs the owner's words"))
	if chosen != nil && (strings.TrimSpace(*chosen) == "" || len([]rune(*chosen)) > LineMax) {
		p.add(fieldChosenOption, bad(FieldMalformed, "must be the key of one of the question's options"))
	}
	return p.refusal("answer")
}

// CheckChosen is the answer's chosen_option against the question's options: one of their keys, and
// none when the question offered none.
func CheckChosen(q *Question, chosen *string) error {
	if chosen == nil || slices.ContainsFunc(q.Options, func(o QuestionOption) bool { return o.Key == *chosen }) {
		return nil
	}
	p := problems{bad(FieldNotAllowed, "must be the key of one of the question's options").of(fieldChosenOption)}
	return p.refusal("answer")
}

func questionText(s *string, required, empty string) issue {
	switch {
	case s == nil && required != "":
		return bad(FieldRequired, required)
	case s == nil:
		return issue{}
	case !utf8.ValidString(*s):
		return bad(FieldMalformed, notUTF8)
	case strings.TrimSpace(*s) == "":
		return bad(FieldMalformed, empty)
	case len(*s) > MarkdownMax:
		return tooLong(MarkdownMax, "is longer than %d bytes")
	}
	return issue{}
}

func optionsProblem(opts []QuestionOption) issue {
	if len(opts) > OptionsMax {
		return tooLong(OptionsMax, "has more than %d options")
	}
	seen := map[string]bool{}
	for _, o := range opts {
		line := func(s string) bool {
			return strings.TrimSpace(s) != "" && utf8.ValidString(s) && !strings.ContainsAny(s, "\r\n") && len([]rune(s)) <= LineMax
		}
		switch {
		case !line(o.Key) || !line(o.Label):
			return bad(FieldMalformed, "each option needs a key and a label, one line each of at most 500 characters")
		case o.Detail != nil && (len(*o.Detail) > MarkdownMax || !utf8.ValidString(*o.Detail)):
			return tooLong(MarkdownMax, "has an option whose detail is longer than %d bytes")
		case seen[o.Key]:
			return bad(FieldNotAllowed, "has two options with the key "+o.Key)
		}
		seen[o.Key] = true
	}
	return issue{}
}

// NewQuestion is a checked input as the question it makes on base, which holds what Ergon sets: the
// id, number, task, attempt, asker and time. It is open, with no answer yet (revision 0).
func NewQuestion(base Question, in QuestionInput) Question {
	base.Body, base.Recommendation, base.Blocking = *in.Body, in.Recommendation, true
	if in.Blocking != nil {
		base.Blocking = *in.Blocking
	}
	base.Options = slices.Clone(in.Options)
	base.Risky = in.Risky
	base.Risky = base.NeedsPasskey()
	base.State, base.AnswerRevision, base.CreatedAt = QuestionOpen, 0, StorageTime(base.CreatedAt)
	base.Key = QuestionKey(base.Number)
	return base
}

// NeedsPasskey reports whether an answer to q is a risky approval (02#11.1): the asker marked it so,
// or it is an approval, which counts as risky with no mark or with risky false. The asker can raise
// the mark and never lower it.
func (q *Question) NeedsPasskey() bool {
	return q.Risky || slices.ContainsFunc(q.Options, func(o QuestionOption) bool {
		return approvalWord(o.Key) || approvalWord(o.Label)
	})
}

func approvalWord(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(s, OptionApprove) || strings.HasPrefix(s, OptionDecline)
}

// Answered records the owner's answer on q at now (Q-5, Q-6): the words verbatim, the option, who
// gave it and for whom; the revision goes up by one. The first answer closes it.
func (q *Question) Answered(answer string, chosen *string, by uuid.UUID, behalf *uuid.UUID, now time.Time) {
	now = StorageTime(now)
	q.Answer, q.ChosenOption, q.AnsweredBy, q.AnsweredOnBehalfOf, q.AnsweredAt = &answer, chosen, &by, behalf, &now
	q.AnswerRevision++
	if q.State == QuestionOpen {
		q.State, q.ClosedAt = QuestionAnswered, &now
	}
}

// Withdrawn closes q without an answer, with the note (Q-7).
func (q *Question) Withdrawn(note *string, now time.Time) {
	now = StorageTime(now)
	q.State, q.WithdrawnNote, q.ClosedAt = QuestionWithdrawn, note, &now
}

// QuestionClosedError is Q-6's and Q-7's refusal of a question that is no longer open.
func QuestionClosedError(q *Question, detail string) error {
	return &RefusalError{Code: CodeQuestionClosed, Detail: detail, State: string(q.State)}
}

// QuestionChanges is what an event about a question records (E-1): the fields the call set, before
// null for a new question.
func QuestionChanges(before *Question, after Question) []Change {
	values := func(q Question) row {
		opts, _ := json.Marshal(q.Options) //nolint:errchkjson // plain strings always encode
		if q.Options == nil {
			opts = nil
		}
		return row{
			names: []string{fieldBody, fieldOptions, fieldRecommendation, fieldBlocking, fieldState, fieldAnswer, fieldChosenOption, fieldAnswerRevision, fieldWithdrawnNote, fieldRisky},
			values: map[string]any{
				fieldBody: q.Body, fieldOptions: rawOrNil(opts), fieldRecommendation: optional(q.Recommendation), fieldBlocking: q.Blocking,
				fieldState: string(q.State), fieldAnswer: optional(q.Answer), fieldChosenOption: optional(q.ChosenOption),
				fieldAnswerRevision: q.AnswerRevision, fieldWithdrawnNote: optional(q.WithdrawnNote), fieldRisky: q.Risky,
			},
		}
	}
	if before == nil {
		return rowChanges(nil, values(after))
	}
	was := values(*before)
	return rowChanges(&was, values(after))
}

func rawOrNil(b []byte) any {
	if b == nil {
		return nil
	}
	return json.RawMessage(b)
}

// QuestionSort orders a task's questions for the bundle (04#8): open ones first, then by number.
func QuestionSort(a, b Question) int {
	ao, bo := a.State == QuestionOpen, b.State == QuestionOpen
	switch {
	case ao && !bo:
		return -1
	case bo && !ao:
		return 1
	}
	return int(a.Number - b.Number)
}

// QuestionFilter selects questions for question.list (04#7): of these states (open when none), of
// these tasks (any when none), blocking or not (either when nil).
type QuestionFilter struct {
	States   []QuestionState
	Tasks    []uuid.UUID
	Blocking *bool
}

// Keeps reports whether q passes f.
func (f QuestionFilter) Keeps(q *Question) bool {
	states := f.States
	if len(states) == 0 {
		states = []QuestionState{QuestionOpen}
	}
	return slices.Contains(states, q.State) && (len(f.Tasks) == 0 || slices.Contains(f.Tasks, q.TaskID)) &&
		(f.Blocking == nil || *f.Blocking == q.Blocking)
}

// QuestionStateValid reports whether s is a value of question_state.
func QuestionStateValid(s string) bool {
	return slices.Contains([]QuestionState{QuestionOpen, QuestionAnswered, QuestionWithdrawn}, QuestionState(s))
}
