package rest

import (
	"errors"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskSearch is GET /tasks/search?q= with task.list's filters (04#7.6, P-04): {items, truncated},
// one row a hit, best first. With no limit the rows stay under 4,000 characters; a miss is an
// empty list.
func (a *api) taskSearch(w http.ResponseWriter, r *http.Request) {
	phrase, args, err := transport.ParseTaskSearch(r.URL.Query())
	if p := (*transport.ParamError)(nil); errors.As(err, &p) {
		badParameter(w, r, p.Name, p.Code, p.Name+" "+p.Problem+".")
		return
	}
	hits, err := a.core.SearchTasks(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.TaskSearch{
		Phrase: phrase, Filter: args.Query.Filter, Parent: args.Parent, CreatedBy: args.CreatedBy, Limit: args.Limit,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	budget := transport.SearchBudget
	if args.Limit != 0 {
		budget = int(domain.BodyJSONMax)
	}
	items, truncated := transport.SearchRows(hits, budget)
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items, "truncated": truncated})
}
