package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/zbmowrey/ergon/handlers/live"
	"github.com/zbmowrey/ergon/handlers/sessions"
)

// Web registers the pages: sign-in and sign-out, and the live dashboard. A guest sees the sign-in
// page and nothing else (S-04 criterion 1): at / and /login, and sent to /login from every other
// path. A signed-in user who opens / or /login goes to the dashboard.
func Web(route *routing.Router, _ *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/", sessions.Create)
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/live", live.Show).Name("dashboard")
		route.Post("/logout", sessions.Destroy)
	})

	route.Fallback(sessions.Nowhere)
}
