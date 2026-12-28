// Package waiting is Waiting on me at /waiting (07#3.3, roadmap rows W5-06 and W5-09): the
// approvals the owner may approve or decline with a note (task.decide_approval), the workers' open
// questions with an answer form, and the tasks in review with accept or request changes (package
// answers).
package waiting

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/answers"
	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/handlers/passkeys"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// Section is one list of the page: its rows, whether more wait than one page shows, and the
// sentence shown instead of rows when the read was refused.
type Section struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor,omitempty"`
	More       bool             `json:"more"`
	Problem    string           `json:"problem"`
	// Passkey says that a decision here needs the owner's passkey (02#11.1).
	Passkey bool `json:"passkey"`
}

// Index renders the page inside the frame. Every list reloads on every signal, as the counts do.
func Index(r *web.Request) *web.Response {
	if to := frame.OpenTask(r); to != nil {
		return to
	}
	core, caller := services.From(r).Core, frame.Caller(r)
	props := inertia.Props{
		"approvals": inertia.Lazy(func(ctx context.Context) (Section, error) {
			return read(ctx, core, caller, domain.StatusNeedsOwner, domain.ReasonApproval, r.URL.Query().Get("approval_cursor"))
		}).LiveOn(realtime.Instance, realtime.Signal{}),
		"review": inertia.Lazy(func(ctx context.Context) (Section, error) {
			return read(ctx, core, caller, domain.StatusInReview, "", "")
		}).LiveOn(realtime.Instance, realtime.Signal{}),
		"questions": inertia.Lazy(func(ctx context.Context) (answers.Questions, error) {
			return answers.List(ctx, core, caller, nil, nil)
		}).LiveOn(realtime.Instance, realtime.Signal{}),
	}
	return inertia.Render("Waiting", frame.With(r, props))
}

// read lists one page of tasks in a status, oldest change first, keeping only those with the
// reason when one is named. A refusal becomes the section's problem.
func read(ctx context.Context, core *ops.Core, caller domain.Caller, status domain.Status, reason domain.StatusReason, cursor string) (Section, error) {
	values := url.Values{
		"status": {string(status)}, "limit": {strconv.Itoa(ops.PageMax)},
	}
	if cursor != "" {
		values.Set("cursor", cursor)
	}
	list, err := services.TaskListQuery(values)
	out, row := Section{Items: []map[string]any{}, Passkey: core.PasskeyRequired()}, services.TaskRow
	if reason == domain.ReasonApproval {
		row = services.ApprovalRow
	}
	// The task cursor counts all waits. Only a further match proves that
	// there is another approval page, and it must be included on that page.
	var last string
	for err == nil {
		var page ops.TaskPage
		page, err = core.ListTasks(ctx, caller, list)
		if err != nil {
			break
		}
		for _, t := range page.Tasks {
			if reason != "" && (t.StatusReason == nil || *t.StatusReason != reason) {
				continue
			}
			if len(out.Items) == ops.PageMax {
				out.More, out.NextCursor = true, last
				return out, nil
			}
			out.Items = append(out.Items, row(t))
			if len(out.Items) == ops.PageMax {
				last = page.CursorAfter(t)
			}
		}
		if reason == "" || !page.More || len(page.Tasks) == 0 {
			out.More = page.More
			return out, nil
		}
		pos := page.Sort.PositionOf(page.Tasks[len(page.Tasks)-1])
		list.After = &pos
	}
	if err != nil {
		problem, ok := services.Problem(err)
		if !ok {
			return Section{}, err
		}
		out.Problem = problem
	}
	return out, nil
}

// Decision is the form under one approval: approved or declined, the owner's note, and where needed the
// passkey's answer. Version is the task's version the owner saw, sent on both the challenge and the decision.
type Decision struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
	Version  int64  `json:"version"`
	Passkey  string `json:"passkey"`
}

// call is the form as task.decide_approval takes it, the same for the challenge and for the decision.
func (f *Decision) call(key string) ops.TaskDecideApproval {
	in := ops.TaskDecideApproval{Task: key, ExpectedVersion: &f.Version, Decision: f.Decision}
	if f.Note != "" {
		in.Note = &f.Note
	}
	return in
}

// Prompt answers with the challenge the owner's passkey signs for one decision on one task.
func Prompt(r *web.Request) *web.Response {
	form, err := r.Validate[Decision]()
	if err != nil {
		return web.Fail(err)
	}
	return passkeys.Answer(services.From(r).Core.PromptApproval(r.Context(), frame.Caller(r), form.call(r.PathValue("key"))))
}

// Rules requires one of the two answers; the core checks the note's length (AP-2).
func (f *Decision) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Decision, rule.Required, rule.In(ops.DecisionApproved, ops.DecisionDeclined)))
}

// Decide records the owner's decision on one approval (task.decide_approval) and returns to the
// page, which says what happened: the decision, or the refusal in words.
func Decide(r *web.Request) *web.Response {
	core, caller := services.From(r).Core, frame.Caller(r)
	key := r.PathValue("key")
	form, err := r.Validate[Decision]()
	if err != nil {
		return web.Fail(err)
	}
	if caller, err = services.WithPasskey(caller, form.Passkey); err == nil {
		_, err = core.DecideApproval(r.Context(), caller, form.call(key))
	}
	switch problem, refused := services.Problem(err); {
	case err == nil:
		inertia.Flash(r, "done", key+" "+form.Decision+".")
	case refused:
		inertia.Flash(r, "problem", key+": "+problem)
	default:
		return web.Fail(errors.Join(errors.New("task.decide_approval"), err))
	}
	return web.Redirect("/waiting")
}
