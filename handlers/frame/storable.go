package frame

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/services"
)

// Storable answers 400 to an address whose query holds a NUL character, which no stored text has
// and PostgreSQL cannot compare. It covers every page's query at once: the views read theirs in
// lazy props, where a refusal is too late to set the status.
type Storable struct{}

// Handle refuses the query or passes the request on.
func (Storable) Handle(r *web.Request, next web.Next) *web.Response {
	if services.HoldsNUL(r.URL.Query()) {
		return web.Abort(http.StatusBadRequest)
	}
	return next(r)
}
