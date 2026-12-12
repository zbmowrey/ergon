package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/commands"
	"github.com/zbmowrey/ergon/database/schema"
	"github.com/zbmowrey/ergon/database/seeders"
	"github.com/zbmowrey/ergon/jobs"
	"github.com/zbmowrey/ergon/listeners"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/resources"
	"github.com/zbmowrey/ergon/routes"
	"github.com/zbmowrey/ergon/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Bare:     routes.Bare,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Two global defaults would change REST and MCP requests before they reach the
			// plain handlers (risk check B2, decision W1-08b): HandleCORS answers preflights and
			// opens /api/* to every origin, and the browser never calls /api in v1 (AR-05,
			// D-16); SpoofMethods turns a POST into PUT, PATCH or DELETE from a header, a query
			// parameter or a form field, and the dashboard sends real methods through Inertia.
			m.Remove(middleware.HandleCORS{}, middleware.SpoofMethods{})

			// 10#7: the framework's own routes are counted here; REST and MCP in services.
			m.Web.Prepend(services.PageMetrics{})
			m.API.Prepend(services.PageMetrics{})

			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: allMigrations(),
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,
		Ticks:     commands.Ticks,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}, nil
}
