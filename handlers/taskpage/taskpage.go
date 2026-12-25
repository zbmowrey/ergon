// Package taskpage is the task page /t/{key} (docs/07-dashboard-views.md section 5, roadmap row
// W5-02): one task's header, owner's words, contract, facts, relations, comments and history as
// one timeline, attachments, and the brief a worker is told. Every read is a catalogue read's core
// function (V-1): task.get with include, task.bundle, comment.list, task.history, attachment.list,
// and attempt.list for the Attempts section (W5-08).
package taskpage

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/answers"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// The tabs of the page (V-5: the address is the state, ?tab=brief).
const (
	TabTask  = "task"
	TabBrief = "brief"
)

// Show renders the task page. An unknown key is not an error page (07#3.7): the page says
// "No task …" with the closest keys. A read that fails shows its words on the page.
func Show(r *web.Request) *web.Response {
	core := services.From(r).Core
	caller := services.UserCaller(r.User[models.User]().ActorID, "")
	key := r.PathValue("key")
	tab := TabTask
	if r.URL.Query().Get("tab") == TabBrief {
		tab = TabBrief
	}
	props := inertia.Props{"requested": key, "tab": tab, "task": nil, "missing": nil, "problems": []string{}, "menu": []string{}}
	got, err := core.GetTaskWith(r.Context(), caller, key, []string{ops.IncludeLinks, ops.IncludeChildren})
	if err != nil {
		refusal, isRefusal := errors.AsType[*domain.RefusalError](err)
		switch {
		case isRefusal && refusal.Code == domain.CodeNotFound:
			closest := refusal.Closest
			if closest == nil {
				closest = []string{}
			}
			props["missing"] = map[string]any{"closest": closest}
			return inertia.Render("Task", props)
		case isRefusal:
			props["problems"] = []string{refusal.Detail}
			return inertia.Render("Task", props)
		}
		return web.Abort(http.StatusInternalServerError)
	}
	rd := reader{ctx: r.Context(), core: core, caller: caller, key: got.Task.Key}
	rd.handles()
	text, err := rd.brief() // first: it reads the parent chain relations shows
	timeline, terr := rd.timeline()
	attachments, aerr := rd.attachments()
	questions, qerr := answers.List(r.Context(), core, caller, []string{got.Task.Key}, questionStates())
	attempts, perr := services.TaskAttempts(r.Context(), core, caller, got.Task.Key)
	loc, zerr := zone(r.Context(), core, caller)
	if err = errors.Join(err, terr, aerr, qerr, perr, zerr); err != nil {
		return web.Abort(http.StatusInternalServerError) // task.get passed, so a later read failing is not a refusal
	}
	props["task"] = services.WithFlags(taskJSON(got.Task, got.Children), got.Flags)
	props["relations"] = rd.relations(got)
	props["timeline"] = timeline
	props["attachments"] = attachments
	props["attempts"] = attempts
	props["brief"] = text
	props["version"] = live(got.Task)
	props["menu"] = MenuFor(got.Task.Status, got.Task.DeletedAt != nil)
	props["editable"] = EditableFields(rd.laneKeys())
	props["zone"] = loc.String()
	props["link_kinds"] = LinkKinds()
	props["questions"] = questions
	props["review"] = got.Task.Status == domain.StatusInReview
	return inertia.Render("Task", props)
}

// questionStates are every state a question can be in: the page shows a task's questions open,
// answered and withdrawn.
func questionStates() []string {
	return []string{string(domain.QuestionOpen), string(domain.QuestionAnswered), string(domain.QuestionWithdrawn)}
}

// live is the page's live prop (W5-04): the task's version, listening on the task's own channel.
// The page does not wait for Inertia to reload it: any signal there refetches the whole page.
func live(t domain.Task) *inertia.Prop {
	version := t.Version
	return inertia.Lazy(func(context.Context) (int64, error) { return version, nil }).
		LiveOn(realtime.TaskChannel(t.ID.String()), realtime.Signal{})
}

// reader reads the page's sections for one task.
type reader struct {
	ctx     context.Context //nolint:containedctx // one request's reads
	core    *ops.Core
	caller  domain.Caller
	key     string
	names   map[string]string
	parents []domain.BundleTask
}

// handles maps actor ids to their handles, so the timeline says who.
func (rd *reader) handles() {
	rd.names = map[string]string{}
	actors, _ := rd.core.ListActors(rd.ctx, rd.caller) // without them, ids stand in for handles
	for _, a := range actors {
		rd.names[a.ID.String()] = a.Handle
	}
}

// who is an actor's handle, or its id when its handle is not known.
func (rd *reader) who(id string) string {
	if h, ok := rd.names[id]; ok {
		return h
	}
	return id
}
