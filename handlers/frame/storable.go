package frame

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/services"
)

// Storable answers 400 to text no store can hold, a NUL character or bytes that are not UTF-8, in
// the address's path or query or in a form's body. It covers every page at once: the views read
// their query in lazy props, where a refusal is too late to set the status.
type Storable struct{}

// Handle refuses the request or passes it on.
func (Storable) Handle(r *web.Request, next web.Next) *web.Response {
	if services.Unstorable(r.URL.Path) || services.UnstorableQuery(r.URL.Query()) {
		return web.Abort(http.StatusBadRequest)
	}
	if err := r.ParseInput(); err != nil {
		return web.Fail(err)
	}
	// The input has no reader but its transforms: this one changes nothing and looks at every
	// value of the parsed body, at once.
	refused := false
	r.Transform(func(_ string, value any) any {
		if text, ok := value.(string); ok && services.Unstorable(text) {
			refused = true
		}
		return value
	})
	if refused {
		return web.Abort(http.StatusBadRequest)
	}
	return next(r)
}
