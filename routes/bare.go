package routes

import (
	"errors"
	"io"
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
	plain.Handle("/api/v1", closeUnread(serveREST))
	plain.Handle("/api/v1/{path...}", closeUnread(serveREST))
	plain.Handle("/mcp", closeUnread(serveMCP))
}

// drained is the longest unread body the server still reads after an answer, to keep the
// connection. It closes the connection behind a longer one.
const drained = 256 << 10

// closeUnread says "Connection: close" on an HTTP/1 answer given before a long body was read, such
// as a 413. Laravel Go v0.5.0 closes that connection without saying so (v0.3.0 said it), and a
// client that sent the whole body then loses its next request to a reset (decision ERG-1973).
func closeUnread(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor == 1 && (r.ContentLength < 0 || r.ContentLength > drained) {
			w.Header().Set("Connection", "close")
			r.Body = &unreadBody{ReadCloser: r.Body, header: w.Header()}
		}
		next(w, r)
	})
}

// unreadBody takes the header back once the body is read to its end.
type unreadBody struct {
	io.ReadCloser
	header http.Header
}

func (b *unreadBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		b.header.Del("Connection")
	}
	return n, err
}

func serveREST(w http.ResponseWriter, r *http.Request) {
	services.From(r.Context()).REST.ServeHTTP(w, r)
}

func serveMCP(w http.ResponseWriter, r *http.Request) {
	services.From(r.Context()).MCP.ServeHTTP(w, r)
}
