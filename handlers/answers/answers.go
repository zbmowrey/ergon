// Package answers is the owner's answers from the dashboard (roadmap row W5-09; O-10, E5.5): the
// workers' questions with an answer form, on Waiting on me and in the task page (question.list,
// question.answer) and a way to take one back (question.withdraw), and accept or request changes on
// a task in review (review.accept, review.request_changes). Every call is the catalogue operation's
// core function (V-1). A refusal comes back in words under the key of the form that sent it, so the
// page shows it beside that form.
package answers

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/handlers/passkeys"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Where a form goes back to after its call: Waiting on me, or the task's page.
const (
	BackWaiting = "waiting"
	BackTask    = "task"
)

// The review decisions the review form offers.
const (
	Accept         = "accept"
	RequestChanges = "request_changes"
)

// Questions is a list of questions: their rows, each with its task's key and title, whether more
// wait than one page shows, and the sentence shown instead of rows when the read was refused.
type Questions struct {
	Items   []map[string]any `json:"items"`
	More    bool             `json:"more"`
	Problem string           `json:"problem"`
}

// List reads one page of questions (question.list): the open ones when states is empty, of the
// given tasks only when tasks is not. A refusal becomes the list's problem.
func List(ctx context.Context, core *ops.Core, caller domain.Caller, tasks, states []string) (Questions, error) {
	out := Questions{Items: []map[string]any{}}
	page, err := core.ListQuestions(ctx, caller, ops.QuestionList{States: states, Tasks: tasks, Limit: ops.PageMax})
	if err != nil {
		problem, ok := services.Problem(err)
		if !ok {
			return Questions{}, err
		}
		out.Problem = problem
		return out, nil
	}
	seen := map[string]map[string]any{}
	for _, v := range page.Questions {
		row := services.QuestionRow(v)
		row["passkey"] = core.PasskeyRequired() && v.Question.Risky // an answer needs the owner's passkey (02#11.1)
		id := v.Question.TaskID.String()
		if _, ok := seen[id]; !ok {
			seen[id] = taskOf(ctx, core, caller, id)
		}
		row["task"] = seen[id]
		out.Items = append(out.Items, row)
	}
	out.More = page.More
	return out, nil
}

// taskOf is a question's task as the row names it: its key, title and status.
func taskOf(ctx context.Context, core *ops.Core, caller domain.Caller, id string) map[string]any {
	t, _ := core.GetTask(ctx, caller, id) // a task it cannot read names nothing; the row still shows
	return map[string]any{"key": t.Key, "version": t.Version, "title": t.Title, "status": string(t.Status)}
}

// AnswerForm is the answer form under one question: the owner's words, the option chosen (none
// when empty), whether it replaces an earlier answer, the question's task, which only a refusal
// reads, and where to go back to.
type AnswerForm struct {
	Version      int64  `json:"version"`
	Answer       string `json:"answer"`
	ChosenOption string `json:"chosen_option"`
	Revision     string `json:"revision"` // a checkbox: any value is on
	Task         string `json:"task"`
	Back         string `json:"back"`
	Passkey      string `json:"passkey"` // the passkey's answer, where one is needed
}

// call is the form as question.answer takes it, the same for the challenge and for the answer.
func (f *AnswerForm) call(ref string) ops.QuestionAnswer {
	in := ops.QuestionAnswer{Question: ref, Revision: f.Revision != ""}
	if f.Version != 0 {
		in.ExpectedVersion = &f.Version
	}
	if strings.TrimSpace(f.Answer) != "" {
		in.Answer = &f.Answer // verbatim (Q-3)
	}
	if c := strings.TrimSpace(f.ChosenOption); c != "" {
		in.ChosenOption = &c
	}
	return in
}

// Prompt answers with the challenge the owner's passkey signs for one answer to one question.
func Prompt(r *web.Request) *web.Response {
	form, err := r.Validate[AnswerForm]()
	if err != nil {
		return web.Fail(err)
	}
	return passkeys.Answer(services.From(r).Core.PromptAnswer(r.Context(), frame.Caller(r), form.call(r.PathValue("question"))))
}

// Rules requires a known place to go back to; the core checks the answer itself (Q-3).
func (f *AnswerForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Back, rule.Required, rule.In(BackWaiting, BackTask)))
}

// Answer records the owner's answer to one question (question.answer) and goes back to the page
// that sent it. A refusal is the form's error, under the key answer_<question key>.
func Answer(r *web.Request) *web.Response {
	form, err := r.Validate[AnswerForm]()
	if err != nil {
		return web.Fail(err)
	}
	ref := r.PathValue("question")
	caller, err := services.WithPasskey(frame.Caller(r), form.Passkey)
	var got ops.QuestionResult
	if err == nil {
		got, err = services.From(r).Core.AnswerQuestion(r.Context(), caller, form.call(ref))
	}
	if err != nil {
		return refusedQuestion(r, "answer_", ref, form.Task, err)
	}
	inertia.Flash(r, "done", got.Question.Question.Key+" answered.")
	return back(form.Back, got.Task.Key)
}

// WithdrawForm is the withdraw form under one open question: the note that says why it no longer
// needs an answer, the question's task, which only a refusal reads, and where to go back to.
type WithdrawForm struct {
	Note string `json:"note"`
	Task string `json:"task"`
	Back string `json:"back"`
}

// Rules requires a known place to go back to; the core requires the note (Q-7).
func (f *WithdrawForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Back, rule.Required, rule.In(BackWaiting, BackTask)))
}

// Withdraw takes one open question back with the note (question.withdraw) and goes back to the page
// that sent it. A refusal is the form's error, under the key withdraw_<question key>.
func Withdraw(r *web.Request) *web.Response {
	form, err := r.Validate[WithdrawForm]()
	if err != nil {
		return web.Fail(err)
	}
	ref := r.PathValue("question")
	in := ops.QuestionWithdraw{Question: ref}
	if strings.TrimSpace(form.Note) != "" {
		in.Note = &form.Note
	}
	got, err := services.From(r).Core.WithdrawQuestion(r.Context(), frame.Caller(r), in)
	if err != nil {
		return refusedQuestion(r, "withdraw_", ref, form.Task, err)
	}
	inertia.Flash(r, "done", got.Question.Question.Key+" withdrawn.")
	return back(form.Back, got.Task.Key)
}

// ReviewForm is the review form on a task in review: accept or request changes, the note (which
// request_changes requires) and where to go back to.
type ReviewForm struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
	Back     string `json:"back"`
}

// Rules requires one of the two decisions and a known place to go back to.
func (f *ReviewForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Decision, rule.Required, rule.In(Accept, RequestChanges)),
		rule.Field(&f.Back, rule.Required, rule.In(BackWaiting, BackTask)),
	)
}

// Review accepts the task's work (review.accept) or sends it back with the note
// (review.request_changes). A refusal is the form's error, under the key review_<task key>.
func Review(r *web.Request) *web.Response {
	form, err := r.Validate[ReviewForm]()
	if err != nil {
		return web.Fail(err)
	}
	core, caller, key := services.From(r).Core, frame.Caller(r), r.PathValue("key")
	in := ops.ReviewNote{Task: key}
	if n := strings.TrimSpace(form.Note); n != "" {
		in.Note = &n
	}
	var t domain.Task
	if form.Decision == Accept {
		t, err = core.AcceptReview(r.Context(), caller, in)
	} else {
		t, err = core.RequestChanges(r.Context(), caller, in)
	}
	if err != nil {
		return refused("review_"+key, err, "")
	}
	done := map[string]string{Accept: " accepted.", RequestChanges: " sent back for changes."}[form.Decision]
	inertia.Flash(r, "done", t.Key+done)
	return back(form.Back, t.Key)
}

func back(to, key string) *web.Response {
	if to == BackTask {
		return web.Redirect("/t/" + key)
	}
	return web.Redirect("/waiting")
}

// refusedQuestion is a refusal of a form about one question. When the question was closed already,
// the words go on to say how: Waiting on me lists open questions only, so nothing else there can.
func refusedQuestion(r *web.Request, form, ref, task string, err error) *web.Response {
	key := strings.ToUpper(ref)
	how := ""
	if refusal, ok := domain.RefusalOf(err); ok && refusal.Code == domain.CodeQuestionClosed && task != "" {
		how = howClosed(r.Context(), services.From(r).Core, frame.Caller(r), task, key)
	}
	return refused(form+key, err, how)
}

// howClosed says when a task's question was closed: by whom when it was answered, with the note when
// it was withdrawn (Ergon keeps no name for that). It is empty when the question cannot be read.
func howClosed(ctx context.Context, core *ops.Core, caller domain.Caller, task, key string) string {
	page, err := core.ListQuestions(ctx, caller, ops.QuestionList{
		Tasks: []string{task}, States: []string{string(domain.QuestionAnswered), string(domain.QuestionWithdrawn)}, Limit: ops.PageMax,
	})
	if err != nil {
		return "" // the refusal itself still shows
	}
	for _, v := range page.Questions {
		if q := v.Question; domain.QuestionKey(q.Number) == key {
			return closedWords(v)
		}
	}
	return ""
}

// closedWords reads a closed question, so closed_at is set (the schema's check).
func closedWords(v ops.QuestionView) string {
	q := v.Question
	at := func(t *time.Time) string { return " at " + t.UTC().Format("2006-01-02 15:04") + " UTC" }
	if q.WithdrawnNote != nil {
		return "Withdrawn" + at(q.ClosedAt) + ": " + *q.WithdrawnNote
	}
	if q.AnsweredAt == nil || v.AnsweredBy == nil {
		return "Closed" + at(q.ClosedAt) + "."
	}
	who := *v.AnsweredBy
	if v.AnsweredOnBehalfOf != nil {
		who += " for " + *v.AnsweredOnBehalfOf
	}
	return "Answered by " + who + at(q.AnsweredAt) + "."
}

// refused is a refusal of one form, in words, as the page's validation errors; more, when it is not
// empty, follows the refusal's own sentence.
func refused(key string, err error, more string) *web.Response {
	if problem, ok := services.Problem(err); ok {
		if more != "" {
			problem = strings.TrimSuffix(problem, ".") + ". " + more
		}
		err = &web.InputError{Fields: validation.Errors{{Field: key, Messages: []string{problem}}}}
	}
	return web.Fail(err)
}
