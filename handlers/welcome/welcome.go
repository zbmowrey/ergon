// Package welcome is the public landing page.
package welcome

import (
	laravel "go.laravel.com"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Show renders the landing page with the framework version.
func Show(*web.Request) *web.Response {
	return inertia.Render("Welcome", inertia.Props{"laravelVersion": laravel.Version})
}
