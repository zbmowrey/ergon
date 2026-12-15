// Package tasks is the List view at /tasks (07#3.1, W5-01).
package tasks

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
)

// Index renders the List inside the frame.
func Index(r *web.Request) *web.Response {
	return inertia.Render("Tasks", frame.With(r, inertia.Props{}))
}
