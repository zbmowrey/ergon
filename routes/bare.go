package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/services"
)

// Bare mounts the two plain handlers (SP-2, docs/01-architecture.md section 5.1): REST under
// /api/v1 and MCP at /mcp, on routes with no session, no CSRF check and no prefix. Every
// method and every path under /api/v1 goes to the REST handler untouched (B2); the body is left
// unread for the handler, and the framework's body limits and route timeout are lifted
// because transport enforces the API's own (B3).
//
// The handlers are read from the request's context at each request (B1), so the routes are
// registered before services.New has built the core.
func Bare(route *routing.Router, _ *config.Config) {
	plain := route.
		Limits(web.Limits{Body: web.NoLimit, Uploads: web.NoLimit, Fields: web.NoLimit, Files: web.NoLimit}).
		Timeout(0)
	// The kernel trims a trailing slash before routing (decision W1-08b), so /api/v1/ arrives
	// as /api/v1, which the wildcard does not match: mount it too, so REST answers it.
	plain.Handle("/api/v1", http.HandlerFunc(serveREST))
	plain.Handle("/api/v1/{path...}", http.HandlerFunc(serveREST))
	plain.Handle("/mcp", http.HandlerFunc(serveMCP))
}

func serveREST(w http.ResponseWriter, r *http.Request) {
	services.From(r.Context()).REST.ServeHTTP(w, r)
}

func serveMCP(w http.ResponseWriter, r *http.Request) {
	services.From(r.Context()).MCP.ServeHTTP(w, r)
}
