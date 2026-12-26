// Package bootstrap builds the options the Laravel Go scaffold runs the application with:
// routes, middleware, views, drivers, jobs, listeners and commands.
package bootstrap

import (
	"time"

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
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/jobs"
	"github.com/zbmowrey/ergon/listeners"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/resources"
	"github.com/zbmowrey/ergon/routes"
	"github.com/zbmowrey/ergon/services"
)

// Options returns the application's configuration for laravel.Run and for the test client.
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

			// The TLS proxy runs in the pod beside web and calls it over loopback (10#4). Its
			// X-Forwarded-* headers are trusted from loopback only, so redirects and generated
			// URLs keep https behind it (risk check B9, decision W1-17a); any other caller's
			// forwarded headers are still dropped.
			m.Proxies = []string{"127.0.0.1", "::1"}

			// 10#7: the framework's own routes are counted here; REST and MCP in services.
			m.Web.Prepend(services.TextUserAgent{})
			m.Web.Prepend(services.PageMetrics{})
			m.API.Prepend(services.PageMetrics{})

			// A live reload must not use up a refusal that waits in the session for a form (LV-8).
			keepSessions(m, cfg)
			m.Web.Prepend(services.BackgroundReads{})

			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Configure: configure,
		Views:     resources.Views,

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

// keepSessions puts services.SessionKeeper around the store of the session middleware. The cookie
// driver has no store and stays as it is.
func keepSessions(m *laravel.Middleware, cfg *config.Config) {
	table := ""
	if cfg.Session.Driver == "database" && cfg.Session.Connection == "" {
		table = cfg.Session.Table
	}
	for i, mw := range m.Web {
		if start, ok := mw.(middleware.StartSession); ok && start.Store != nil {
			m.Web[i] = middleware.StartSession{Store: services.SessionKeeper{Store: start.Store, Table: table}}
		}
	}
}

// configure adjusts what the environment cannot say safely. Sessions stay on the server (S-04
// criterion 4, decision W2-18c): unset, SESSION_DRIVER means cookie sessions, which live in the
// browser, so a cookie copied before sign-out would still sign in after it. Ergon keeps them in
// the database instead; the other drivers keep them on the server already. A process with no
// database (the image's route listing) has no login user to sign in, and keeps the default. And
// no browser may send its own events on a channel (S-14 criterion 3; 06#3): Reverb refuses client
// events for every application, whatever REVERB_APP_ACCEPT_CLIENT_EVENTS_FROM says (decision
// W2-18d). A body may pause as long as the longest request may last: transport ends a slow request
// with a 503 to retry, and the framework's shorter default would make that a 500 (decision ERG-1973).
func configure(cfg *config.Config, _ *config.Env) {
	cfg.Server.BodyTimeout = domain.UploadSeconds * time.Second
	if cfg.Session.Driver == "cookie" && cfg.Database.URL != "" {
		cfg.Session.Driver = "database"
	}
	for i := range cfg.Reverb.Apps {
		cfg.Reverb.Apps[i].ClientEvents = config.ClientEventsFromNone
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":     config.From(r).App.Name,
		"status":   r.Session().Get("status"),
		"echo.key": echoKey(config.From(r)),
	}, nil
}

// echoKey is the Reverb application key browsers connect with (never the secret), shared with
// every page so the browser reads it at run time and one released image serves any deployment
// (risk check A2, decision W1-17b). It is empty when broadcasting does not go through Reverb.
func echoKey(cfg *config.Config) string {
	if c := cfg.Broadcasting.Connections[cfg.Broadcasting.Connection]; c.Driver == "reverb" {
		return c.Key
	}
	return ""
}
