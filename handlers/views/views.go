// Package views is the dashboard's surface for saved views (07#8, roadmap row W6-03): save,
// delete, make default and move, each the catalogue operation's core function (V-1). The views
// menu and the /views/<slug> page that read them are W6-09's. A refusal comes back in words under
// the form's key, so a page shows it beside the form; a name in use is the name field's
// (O-12 criterion 4: the page offers to replace that view or choose another name).
package views

import (
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// SaveForm is the Save and Save as form: the view's id and the version read when it replaces one,
// its name, kind and query, whether it is hidden, and the page to go back to.
type SaveForm struct {
	ID              string `json:"id"`
	ExpectedVersion int64  `json:"expected_version"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	Query           string `json:"query"`
	Hidden          bool   `json:"hidden"`
	Back            string `json:"back"`
}

// Rules requires a name and a kind; the core checks them (07#8).
func (f *SaveForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required), rule.Field(&f.Kind, rule.Required))
}

// Save creates a view, or replaces the one the form names at the version it read (view.save).
func Save(r *web.Request) *web.Response {
	form, err := r.Validate[SaveForm]()
	if err != nil {
		return web.Fail(err)
	}
	in := domain.ViewSave{Name: form.Name, Kind: domain.ViewKind(form.Kind), Query: form.Query, Hidden: form.Hidden}
	if form.ID != "" {
		id, bad := parseView(form.ID)
		if bad != nil {
			return bad
		}
		in.ID, in.ExpectedVersion = &id.ID, &form.ExpectedVersion
	}
	saved, err := services.From(r).Core.SaveView(r.Context(), frame.Caller(r), ops.ViewSaveInput{View: in})
	if err != nil {
		return refused("name", err)
	}
	inertia.Flash(r, "done", "View "+saved.View.Name+" saved.")
	return web.Redirect(back(form.Back))
}

// BackForm is a form with nothing but the page to go back to.
type BackForm struct {
	Back string `json:"back"`
}

// Delete deletes the view in the path (view.delete); a built-in one is hidden (SV-4).
func Delete(r *web.Request) *web.Response {
	form, err := r.Validate[BackForm]()
	if err != nil {
		return web.Fail(err)
	}
	id, bad := parseView(r.PathValue("view"))
	if bad != nil {
		return bad
	}
	got, err := services.From(r).Core.DeleteView(r.Context(), frame.Caller(r), id)
	if err != nil {
		return refused("view", err)
	}
	done := map[bool]string{true: " hidden.", false: " deleted."}[got.Hidden]
	inertia.Flash(r, "done", "View "+got.View.Name+done)
	return web.Redirect(back(form.Back))
}

// Default makes the view in the path the one / opens (view.set_default).
func Default(r *web.Request) *web.Response {
	form, err := r.Validate[BackForm]()
	if err != nil {
		return web.Fail(err)
	}
	id, bad := parseView(r.PathValue("view"))
	if bad != nil {
		return bad
	}
	v, err := services.From(r).Core.SetDefaultView(r.Context(), frame.Caller(r), id)
	if err != nil {
		return refused("view", err)
	}
	inertia.Flash(r, "done", v.Name+" opens at /.")
	return web.Redirect(back(form.Back))
}

// MoveForm is the views menu's move: the view's new position, and the page to go back to.
type MoveForm struct {
	Position string `json:"position"`
	Back     string `json:"back"`
}

// Rules requires a position.
func (f *MoveForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Position, rule.Required))
}

// Move puts the view in the path at a new position in the menu (view.move).
func Move(r *web.Request) *web.Response {
	form, err := r.Validate[MoveForm]()
	if err != nil {
		return web.Fail(err)
	}
	id, bad := parseView(r.PathValue("view"))
	if bad != nil {
		return bad
	}
	position, err := strconv.ParseInt(form.Position, 10, 64)
	if err != nil {
		return refused("position", &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "position must be a whole number"})
	}
	v, err := services.From(r).Core.MoveView(r.Context(), frame.Caller(r), ops.ViewMoveInput{ID: id.ID, Position: position})
	if err != nil {
		return refused("position", err)
	}
	inertia.Flash(r, "done", v.Name+" moved.")
	return web.Redirect(back(form.Back))
}

// parseView names the view ref's id, or answers not_found under the form's key.
func parseView(ref string) (ops.ViewInput, *web.Response) {
	id, err := services.ParseID(ref)
	if err != nil {
		return ops.ViewInput{}, refused("view", &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityView, Detail: "no view " + ref})
	}
	return ops.ViewInput{ID: id}, nil
}

// back is the page a form goes back to: a path on this site, else the List.
func back(to string) string {
	if strings.HasPrefix(to, "/") && !strings.HasPrefix(to, "//") && !strings.Contains(to, "\\") {
		return to
	}
	return "/tasks"
}

// refused is a refusal of one form, in words, as the page's validation errors.
func refused(key string, err error) *web.Response {
	if problem, ok := services.Problem(err); ok {
		err = &web.InputError{Fields: validation.Errors{{Field: key, Messages: []string{problem}}}}
	}
	return web.Fail(err)
}
