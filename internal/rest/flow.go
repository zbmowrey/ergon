package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// flowSummary is GET /flow/summary?status=&lane=&project=&priority=&limit=&days=&from= (04#7,
// 07#10): the counts of the open tasks, those that need attention and, with days, the period's
// flow numbers.
func (a *api) flowSummary(w http.ResponseWriter, r *http.Request) {
	args, perr := transport.ParseFlowSummary(r.URL.Query())
	var in ops.FlowQuery
	if perr == nil {
		in, perr = transport.FlowQueryOf(args)
	}
	if perr != nil {
		badParameter(w, r, perr.Name, perr.Code, perr.Name+" "+perr.Problem+".")
		return
	}
	got, err := a.core.SummarizeFlow(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.FlowJSON(got))
}
