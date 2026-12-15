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
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// Section is one list of the page: its rows, whether more wait than one page shows, and the
// sentence shown instead of rows when the read was refused.
type Section struct {
	Items   []map[string]any `json:"items"`
	More    bool             `json:"more"`
	Problem string           `json:"problem"`
}

// Index renders the page inside the frame. Every list reloads on every signal, as the counts do.
func Index(r *web.Request) *web.Response {
	if to := frame.OpenTask(r); to != nil {
		return to
	}
	core, caller := services.From(r).Core, frame.Caller(r)
	props := inertia.Props{
		"approvals": inertia.Lazy(func(ctx context.Context) (Section, error) {
			return read(ctx, core, caller, domain.StatusNeedsOwner, domain.ReasonApproval)
		}).LiveOn(realtime.Instance, realtime.Signal{}),
		"review": inertia.Lazy(func(ctx context.Context) (Section, error) {
			return read(ctx, core, caller, domain.StatusInReview, "")
		}).LiveOn(realtime.Instance, realtime.Signal{}),
		"questions": inertia.Lazy(func(ctx context.Context) (answers.Questions, error) {
			return answers.List(ctx, core, caller, nil, nil)
		}).LiveOn(realtime.Instance, realtime.Signal{}),
	}
	return inertia.Render("Waiting", frame.With(r, props))
}

// read lists one page of tasks in a status, oldest change first, keeping only those with the
// reason when one is named. A refusal becomes the section's problem.
func read(ctx context.Context, core *ops.Core, caller domain.Caller, status domain.Status, reason domain.StatusReason) (Section, error) {
	list, err := services.TaskListQuery(url.Values{
		"status": {string(status)}, "limit": {strconv.Itoa(ops.PageMax)},
	})
	out := Section{Items: []map[string]any{}}
	if err == nil {
		var page ops.TaskPage
		page, err = core.ListTasks(ctx, caller, list)
		for _, t := range page.Tasks {
			if reason == "" || (t.StatusReason != nil && *t.StatusReason == reason) {
				out.Items = append(out.Items, services.TaskRow(t))
			}
		}
		out.More = page.NextCursor() != ""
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

// Decision is the form under one approval: approved or declined, and the owner's note.
type Decision struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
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
	decision := form.Decision
	in := ops.TaskDecideApproval{Task: key, Decision: decision}
	if form.Note != "" {
		in.Note = &form.Note
	}
	_, err = core.DecideApproval(r.Context(), caller, in)
	switch problem, refused := services.Problem(err); {
	case err == nil:
		inertia.Flash(r, "done", key+" "+decision+".")
	case refused:
		inertia.Flash(r, "problem", key+": "+problem)
	default:
		return web.Fail(errors.Join(errors.New("task.decide_approval"), err))
	}
	return web.Redirect("/waiting")
}
