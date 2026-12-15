// Package workers is the Workers view at /workers (07#3.4, O-18, W6-05): each agent with its open
// attempts and lease state, who is idle or not seen recently, and each lane with the work nobody is
// pulling. It reads actor.list, attempt.list and queue.peek only; hold and unhold are the two
// operations of C-18.
package workers

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// idleWindow is dashboard.idle_window_hours' default (07#3.4): an agent with no open attempt is idle
// when it ended one inside it, and "not seen recently" otherwise.
const idleWindow = 24 * time.Hour

// endedPages bounds how many pages of ended attempts the idle test reads.
const endedPages = 5

// The groups of a worker, in the order the page lists them.
const (
	groupWorking = "working"  // an open attempt whose lease is live
	groupStalled = "stalled"  // open attempts, none of them live (late, expired or stopped)
	groupIdle    = "idle"     // no open attempt, one ended inside the idle window
	groupNotSeen = "not_seen" // no open attempt and none ended inside the window
)

// Page is the view: the workers table, the lanes table, or the sentence shown instead.
type Page struct {
	Workers []map[string]any `json:"workers"`
	Lanes   []map[string]any `json:"lanes"`
	Problem string           `json:"problem"`
}

// Show renders the page inside the frame; it reloads on every signal on the instance channel.
func Show(r *web.Request) *web.Response {
	core, caller := services.From(r).Core, frame.Caller(r)
	props := inertia.Props{
		"workers": inertia.Lazy(func(ctx context.Context) (Page, error) { return read(ctx, core, caller, time.Now()) }).
			LiveOn(realtime.Instance, realtime.Signal{}),
	}
	return inertia.Render("Workers", frame.With(r, props))
}

// reader is who reads: the core and the caller it reads as.
type reader struct {
	core   *ops.Core
	caller domain.Caller
}

// sets are the attempts by holder handle: the open ones and the ended ones.
type sets struct{ open, ended map[string][]ops.AttemptView }

func read(ctx context.Context, core *ops.Core, caller domain.Caller, now time.Time) (Page, error) {
	rd := reader{core, caller}
	out := Page{Workers: []map[string]any{}, Lanes: []map[string]any{}}
	actors, err := core.ListActors(ctx, caller)
	if err == nil {
		var s sets
		if s.open, err = attempts(ctx, core, caller, []string{"claimed", "running", "waiting"}, 0); err == nil {
			s.ended, err = attempts(ctx, core, caller, []string{"ended"}, endedPages)
		}
		if err == nil {
			out.Workers, err = rd.workersTable(ctx, actors, s, now)
		}
	}
	if err == nil {
		out.Lanes, err = lanesTable(ctx, core, caller)
	}
	if err != nil {
		problem, ok := services.Problem(err)
		if !ok {
			return Page{}, err
		}
		return Page{Workers: []map[string]any{}, Lanes: []map[string]any{}, Problem: problem}, nil
	}
	return out, nil
}

// attempts reads attempt.list for the states, by holder handle; pages caps the pages read (0: all).
func attempts(ctx context.Context, core *ops.Core, caller domain.Caller, states []string, pages int) (map[string][]ops.AttemptView, error) {
	out := map[string][]ops.AttemptView{}
	in := ops.AttemptList{States: states, Order: ops.AttemptOrderClaimed, Limit: ops.PageMax}
	for n := 1; ; n++ {
		page, err := core.ListAttempts(ctx, caller, in)
		if err != nil {
			return nil, err
		}
		for _, v := range page.Attempts {
			out[v.Holder] = append(out[v.Holder], v)
		}
		if !page.More || len(page.Attempts) == 0 || (pages > 0 && n >= pages) {
			return out, nil
		}
		in.Cursor = page.Attempts[len(page.Attempts)-1].Attempt.ID.String()
	}
}

// workersTable is one row per enabled agent (07#3.4), in handle order as actor.list gives them.
func (rd reader) workersTable(ctx context.Context, actors []domain.Actor, s sets, now time.Time) ([]map[string]any, error) {
	rows := []map[string]any{}
	for _, a := range actors {
		if a.Kind != domain.ActorAgent || a.DisabledAt != nil {
			continue
		}
		row := map[string]any{
			"handle": a.Handle, "display_name": a.DisplayName, "agent_kind": a.AgentKind, "last_seen_at": a.LastSeenAt,
			"held": nil, "worker_label": nil,
		}
		if a.HeldAt != nil {
			row["held"] = map[string]any{"at": a.HeldAt, "by": a.HeldBy, "reason": a.HeldReason}
		}
		list := []map[string]any{}
		live := false
		for _, v := range s.open[a.Handle] {
			t, err := rd.core.GetTask(ctx, rd.caller, v.Attempt.TaskID.String())
			if err != nil {
				return nil, err
			}
			item := services.AttemptRow(v)
			item["task_key"], item["task_title"] = t.Key, t.Title
			list = append(list, item)
			live = live || v.LeaseState == domain.LeaseLive
		}
		row["attempts"] = list
		row["worker_label"] = label(s.open[a.Handle], s.ended[a.Handle])
		row["group"] = group(len(list) > 0, live, s.ended[a.Handle], now)
		rows = append(rows, row)
	}
	return rows, nil
}

// label is the worker_label of the latest attempt, open or ended.
func label(open, ended []ops.AttemptView) any {
	var latest *ops.AttemptView
	for _, vs := range [][]ops.AttemptView{open, ended} {
		for i := range vs {
			v := &vs[i]
			if v.Attempt.WorkerLabel != nil && (latest == nil || v.Attempt.ClaimedAt.After(latest.Attempt.ClaimedAt)) {
				latest = v
			}
		}
	}
	if latest == nil {
		return nil
	}
	return *latest.Attempt.WorkerLabel
}

// group places a worker: one whose open attempts are late or expired is not counted as working.
func group(hasOpen, live bool, ended []ops.AttemptView, now time.Time) string {
	switch {
	case hasOpen && live:
		return groupWorking
	case hasOpen:
		return groupStalled
	}
	for _, v := range ended {
		if v.Attempt.EndedAt != nil && now.Sub(*v.Attempt.EndedAt) <= idleWindow {
			return groupIdle
		}
	}
	return groupNotSeen
}

// lanesTable is one row per lane that is not archived, in position order: queue.peek's numbers, the
// next task, the open attempts by lease state, and the marker for work nobody is pulling.
func lanesTable(ctx context.Context, core *ops.Core, caller domain.Caller) ([]map[string]any, error) {
	lanes, err := core.ListLanes(ctx, caller, false)
	if err != nil {
		return nil, err
	}
	peeks, err := core.PeekQueue(ctx, caller, ops.QueuePeek{Limit: 1})
	if err != nil {
		return nil, err
	}
	byKey := map[string]ops.LanePeek{}
	for _, p := range peeks {
		byKey[p.Lane] = p
	}
	rows := []map[string]any{}
	for _, l := range lanes {
		p := byKey[l.Key]
		states := map[string]int{}
		for _, v := range p.OpenAttempts {
			states[string(v.LeaseState)]++
		}
		var next any
		if len(p.Next) > 0 {
			next = map[string]any{"key": p.Next[0].Key, "title": p.Next[0].Title}
		}
		rows = append(rows, map[string]any{
			"key": l.Key, "name": l.Name, "eligible": p.EligibleCount, "next": next, "open": len(p.OpenAttempts),
			"lease_states": states, "nobody_pulling": p.EligibleCount > 0 && len(p.OpenAttempts) == 0,
		})
	}
	return rows, nil
}

// Hold is the form under a worker: why the owner holds it, or lets it go (C-18).
type Hold struct {
	Reason string `json:"reason"`
}

// Rules requires a reason; the core checks its length.
func (f *Hold) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Reason, rule.Required))
}

// Place holds a worker (actor.hold): its claims are refused and its open attempt is not late.
func Place(r *web.Request) *web.Response { return change(r, true) }

// Release lets a held worker claim again (actor.unhold).
func Release(r *web.Request) *web.Response { return change(r, false) }

func change(r *web.Request, hold bool) *web.Response {
	form, err := r.Validate[Hold]()
	if err != nil {
		return web.Fail(err)
	}
	core, caller, handle := services.From(r).Core, frame.Caller(r), r.PathValue("handle")
	in := ops.ActorHoldInput{Handle: handle, Reason: new(strings.TrimSpace(form.Reason))}
	word := "held"
	if hold {
		_, err = core.HoldActor(r.Context(), caller, in)
	} else {
		_, err = core.UnholdActor(r.Context(), caller, in)
		word = "released"
	}
	switch problem, refused := services.Problem(err); {
	case err == nil:
		inertia.Flash(r, "done", handle+" "+word+".")
	case refused:
		inertia.Flash(r, "problem", handle+": "+problem)
	default:
		return web.Fail(errors.Join(errors.New("actor.hold"), err))
	}
	return web.Redirect("/workers")
}
