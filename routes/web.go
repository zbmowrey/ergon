package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/live"
	"github.com/zbmowrey/ergon/handlers/sessions"
	"github.com/zbmowrey/ergon/handlers/welcome"
)

// Web registers the pages: the landing page, sign-in and sign-out, and the live dashboard.
func Web(route *routing.Router, _ *config.Config) {
	route.Get("/", welcome.Show)

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/live", live.Show).Name("dashboard")
		route.Post("/logout", sessions.Destroy)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
