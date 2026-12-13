package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// laneList is GET /lanes: the lanes as {items}, archived ones with include_archived=true.
func (a *api) laneList(w http.ResponseWriter, r *http.Request) {
	include := r.URL.Query().Get("include_archived")
	if include != "" && include != "true" && include != "false" {
		badParameter(w, r, "include_archived", domain.FieldWrongType, "include_archived must be true or false.")
		return
	}
	lanes, err := a.core.ListLanes(r.Context(), transport.Caller(r, domain.SurfaceAPI), include == "true")
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(lanes))
	for _, l := range lanes {
		items = append(items, transport.LaneJSON(l))
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items})
}
