package views

import (
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/handlers/sessions"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/services"
)

// ViewParam is the address word that says which saved view a page was opened from, so the page can
// call it "modified" once the filters change (SV-1). The readers ignore it.
const ViewParam = "v"

// kindPath is the page each kind of view opens (07#8, SV-3).
func kindPath(k domain.ViewKind) string {
	return map[domain.ViewKind]string{
		domain.ViewList: "/tasks", domain.ViewBoard: "/board", domain.ViewFlow: "/flow",
		domain.ViewWaiting: "/waiting", domain.ViewWorkers: "/workers",
	}[k]
}

// Address is the page address that opens the view: its query exactly as saved (O-12 criterion 1,
// O-19 criterion 2), then the word that names the view.
func Address(v domain.View) string {
	query := url.Values{ViewParam: {v.Slug}}.Encode()
	if v.Query != "" {
		query = v.Query + "&" + query
	}
	return kindPath(v.Kind) + "?" + query
}

// Open is /views/<slug> (SV-3): it sends the owner to the view's page with its query. A slug no
// view has, or a built-in view that is hidden, is a page that says so, not an error page (07#3.7).
func Open(r *web.Request) *web.Response {
	all, err := services.From(r).Core.ListViews(r.Context(), frame.Caller(r))
	if err != nil {
		return web.Fail(err)
	}
	slug := r.PathValue("slug")
	for _, v := range all {
		if v.Slug == slug && !v.Hidden {
			return web.Redirect(Address(v))
		}
	}
	return inertia.Render("ViewMissing", frame.With(r, inertia.Props{"requested": slug}))
}

// Landing is / (O-12 criterion 3): a guest sees the sign-in page; a signed-in owner lands on the
// default saved view, or the List when none is marked.
func Landing(r *web.Request) *web.Response {
	if !auth.Check(r) {
		return sessions.Create(r)
	}
	all, err := services.From(r).Core.ListViews(r.Context(), frame.Caller(r))
	if err == nil {
		for _, v := range all {
			if v.IsDefault && !v.Hidden {
				return web.Redirect(Address(v))
			}
		}
	}
	return web.Redirect("/tasks")
}
