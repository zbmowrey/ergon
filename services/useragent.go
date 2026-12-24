package services

import (
	"net/http"
	"unicode/utf8"

	"go.laravel.com/web"
)

// TextUserAgent answers 400 to a User-Agent that is not UTF-8. A session kept in the database
// stores it, after the page has answered, and PostgreSQL would fail that write with a 500.
type TextUserAgent struct{}

// Handle refuses the request, before there is a session to write, or passes it on.
func (TextUserAgent) Handle(r *web.Request, next web.Next) *web.Response {
	if !utf8.ValidString(r.UserAgent()) {
		return web.Abort(http.StatusBadRequest)
	}
	return next(r)
}
