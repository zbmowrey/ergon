// Package frame is what every dashboard view shares (07#2, W5-01): the count of tasks in each
// status, a live prop that reloads on every signal on the instance channel.
package frame

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// Caller is the signed-in user as the core's caller, on the dashboard's surface.
func Caller(r *web.Request) domain.Caller {
	return services.UserCaller(r.User[models.User]().ActorID, "")
}

// With adds the frame's props to a view's: counts, every status with its number of tasks.
func With(r *web.Request, props inertia.Props) inertia.Props {
	core, caller := services.From(r).Core, Caller(r)
	props["counts"] = inertia.Lazy(func(ctx context.Context) (map[domain.Status]int, error) {
		return core.CountTasksByStatus(ctx, caller)
	}).LiveOn(realtime.Instance, realtime.Signal{})
	props["seq"] = inertia.Lazy(func(ctx context.Context) (int64, error) { return Seq(ctx, core, caller) })
	return props
}
