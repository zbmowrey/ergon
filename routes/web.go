package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/zbmowrey/ergon/handlers/answers"
	"github.com/zbmowrey/ergon/handlers/board"
	"github.com/zbmowrey/ergon/handlers/flow"
	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/handlers/passkeys"
	"github.com/zbmowrey/ergon/handlers/sessions"
	"github.com/zbmowrey/ergon/handlers/settings"
	"github.com/zbmowrey/ergon/handlers/taskpage"
	"github.com/zbmowrey/ergon/handlers/tasks"
	"github.com/zbmowrey/ergon/handlers/today"
	"github.com/zbmowrey/ergon/handlers/views"
	"github.com/zbmowrey/ergon/handlers/waiting"
	"github.com/zbmowrey/ergon/handlers/workers"
)

// Web registers the pages: sign-in and sign-out, and the dashboard's views (the skeleton's /live
// page is gone, W5-12; the deploy smoke reads the List). A guest sees the sign-in page and nothing else (S-04 criterion 1):
// at / and /login, and sent to /login from every other path. A signed-in user who opens / or
// /login goes to the dashboard, the List at /tasks (07#3, W5-01).
func Web(route *routing.Router, _ *config.Config) {
	route.Get("/", views.Landing)
	route.Middleware(auth.RedirectIfAuthenticated{}, frame.Storable{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}, frame.Storable{}).Group(func(route *routing.Router) {
		route.Get("/tasks", tasks.Index).Name("dashboard")
		route.Get("/board", board.Show).Name("board")
		route.Post("/board/{key}/move", board.Move)
		route.Get("/t/{key}", taskpage.Show).Name("task")
		route.Get("/attachments/{attachment}/content", taskpage.File)
		route.Get("/new", taskpage.New)
		route.Post("/tasks", taskpage.Create)
		route.Post("/t/{key}/comments", taskpage.Comment)
		route.Post("/t/{key}/comments/edit", taskpage.CommentEdit)
		route.Post("/t/{key}/status", taskpage.Status)
		route.Post("/t/{key}/takeback", taskpage.TakeBack)
		route.Post("/t/{key}/move", taskpage.Move)
		route.Post("/t/{key}/fields", taskpage.Edit)
		route.Post("/t/{key}/tags", taskpage.Tags)
		route.Post("/t/{key}/links", taskpage.Link)
		route.Post("/t/{key}/links/remove", taskpage.Unlink)
		route.Get("/waiting", waiting.Index).Name("waiting")
		route.Get("/today", today.Show).Name("today")
		route.Get("/flow", flow.Show).Name("flow")
		route.Get("/workers", workers.Show).Name("workers")
		route.Post("/workers/{handle}/hold", workers.Place)
		route.Post("/workers/{handle}/unhold", workers.Release)
		route.Get("/frame/since", frame.Since)
		route.Post("/waiting/{key}/passkey", waiting.Prompt)
		route.Post("/waiting/{key}/decide", waiting.Decide)
		route.Post("/questions/{question}/passkey", answers.Prompt)
		route.Post("/questions/{question}/answer", answers.Answer)
		route.Post("/questions/{question}/withdraw", answers.Withdraw)
		route.Post("/t/{key}/review", answers.Review)
		route.Get("/views/{slug}", views.Open)
		route.Post("/views", views.Save)
		route.Post("/views/{view}/delete", views.Delete)
		route.Post("/views/{view}/default", views.Default)
		route.Post("/views/{view}/move", views.Move)
		route.Get("/passkeys", passkeys.Show).Name("passkeys")
		route.Post("/passkeys/prompt", passkeys.Prompt)
		route.Post("/passkeys", passkeys.Store)
		route.Get("/settings", settings.Index).Name("settings")
		route.Post("/settings", settings.Update)
		route.Post("/logout", sessions.Destroy)
	})

	route.Fallback(sessions.Nowhere)
}
