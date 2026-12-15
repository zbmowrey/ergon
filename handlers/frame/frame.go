// Package frame is what every dashboard view shares (07#2, W5-01): the count of tasks in each
// status, a live prop that reloads on every signal on the instance channel.
package frame

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// Caller is the signed-in user as the core's caller, on the dashboard's surface.
func Caller(r *web.Request) domain.Caller {
	return services.UserCaller(r.User[models.User]().ActorID, "")
}

// StuckCount is how many open tasks need attention as stuck (07#2, O-08 criterion 4), read from
// flow.summary (W6-04): every open task is counted.
func StuckCount(ctx context.Context, core *ops.Core, caller domain.Caller) (int, error) {
	s, err := core.SummarizeFlow(ctx, caller, ops.FlowQuery{Attention: 1})
	return s.Stuck, err
}

// OpenTask answers an address that holds task=<key> (SV-3) with the task page, or nil. The detail
// pane is the task page (decision W6-09a): the link works on every view; the view's filters are
// kept by the page's Back, not beside the pane.
func OpenTask(r *web.Request) *web.Response {
	key := strings.TrimSpace(r.URL.Query().Get("task"))
	if key == "" {
		return nil
	}
	return web.Redirect("/t/" + url.PathEscape(key))
}

// With adds the frame's props to a view's: counts, every status with its number of tasks.
func With(r *web.Request, props inertia.Props) inertia.Props {
	core, caller := services.From(r).Core, Caller(r)
	props["counts"] = inertia.Lazy(func(ctx context.Context) (map[domain.Status]int, error) {
		return core.CountTasksByStatus(ctx, caller)
	}).LiveOn(realtime.Instance, realtime.Signal{})
	// Deferred: the count scans the open tasks for flags, which must not hold up the view's first screen (O-01 criterion 3).
	props["stuck"] = inertia.Defer(func(ctx context.Context) (int, error) {
		return StuckCount(ctx, core, caller)
	}).LiveOn(realtime.Instance, realtime.Signal{})
	props["views"] = inertia.Lazy(func(ctx context.Context) ([]map[string]any, error) {
		all, err := core.ListViews(ctx, caller)
		out := []map[string]any{}
		for _, v := range all {
			if !v.Hidden {
				out = append(out, map[string]any{
					"id": v.ID, "position": v.Position, "slug": v.Slug, "name": v.Name, "kind": v.Kind, "query": v.Query,
					"is_default": v.IsDefault, "builtin": v.Builtin, "version": v.Version,
				})
			}
		}
		return out, err
	}).LiveOn(realtime.Instance, realtime.Signal{})
	props["seq"] = inertia.Lazy(func(ctx context.Context) (int64, error) { return Seq(ctx, core, caller) })
	return props
}
