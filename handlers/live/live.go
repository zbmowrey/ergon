// Package live is the signed-in page with one live prop (docs/11-roadmap.md section 4.2, PH-04):
// the standing proof that realtime works. Its prop is the number of tasks (phase 1's was the
// number of probes).
package live

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// Task is what the page shows of one task: its key and title, nothing more.
type Task struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// Show renders the page. Its live prop, tasks, reloads on every signal on the instance
// channel. With ?task=<id> it also shows that task, reloaded only by signals on the task's
// own channel (R2; the detail pane of phase 5 takes its place).
func Show(r *web.Request) *web.Response {
	core := services.From(r).Core
	caller := services.UserCaller(r.User[models.User]().ActorID, "")

	props := inertia.Props{
		"tasks": inertia.Lazy(func(ctx context.Context) (int, error) {
			return core.CountTasks(ctx, caller)
		}).LiveOn(realtime.Instance, realtime.Signal{}),
	}

	if raw := r.URL.Query().Get("task"); raw != "" {
		id, err := services.ParseID(raw)
		if err != nil {
			return web.Abort(http.StatusNotFound)
		}
		props["task"] = inertia.Lazy(func(ctx context.Context) (*Task, error) {
			t, err := core.GetTask(ctx, caller, id.String())
			if err != nil {
				return nil, nil //nolint:nilerr // a task not filed yet shows as none
			}
			return &Task{ID: t.ID.String(), Key: t.Key, Title: t.Title, CreatedAt: t.CreatedAt}, nil
		}).LiveOn(realtime.TaskChannel(id.String()), realtime.Signal{})
	}

	return inertia.Render("Live", props)
}
