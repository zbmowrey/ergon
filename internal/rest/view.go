package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// viewList is GET /views (04#6.2): the saved views and the built-in ones in menu order, so a caller
// such as Conductor can link to a view by name (/views/<slug>).
func (a *api) viewList(w http.ResponseWriter, r *http.Request) {
	views, err := a.core.ListViews(r.Context(), transport.Caller(r, domain.SurfaceAPI))
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(views))
	for _, v := range views {
		items = append(items, transport.ViewJSON(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items})
}

// viewSave is POST /views (W6-03d): {id, expected_version, name, kind, query, hidden, reason}. It
// creates a view (201) or replaces the one id names at the version read (200), as the dashboard's
// Save does; a name whose slug another view has is refused duplicate.
func (a *api) viewSave(w http.ResponseWriter, r *http.Request) {
	putRow(w, r, func(in domain.ViewSave, reason *string) (map[string]any, bool, error) {
		saved, err := a.core.SaveView(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.ViewSaveInput{View: in, Reason: reason})
		return transport.ViewJSON(saved.View), saved.Created, err
	})
}
