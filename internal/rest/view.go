package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// viewList is GET /views (04#6.2): the saved views and the built-in ones in menu order, so a caller
// such as Conductor can link to a view by name (/views/<slug>). The writes are the dashboard's.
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
