package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// metaDescribe is GET /meta: the enums, the fields with their rules, every limit and every setting
// with its value (04#6.2, S-08 criterion 4).
func (a *api) metaDescribe(w http.ResponseWriter, r *http.Request) {
	m, err := a.core.DescribeMeta(r.Context(), transport.Caller(r, domain.SurfaceAPI))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}
