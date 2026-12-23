package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// runReport is POST /runs (02#22): a scheduler's report of one run, answered {verdict, run}, 201
// for the run's first report and 200 for every other, whatever its verdict.
func (a *api) runReport(w http.ResponseWriter, r *http.Request) {
	putRow(w, r, func(in domain.RunReport, reason *string) (map[string]any, bool, error) {
		got, err := a.core.ReportRun(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.RunReportInput{Report: in, Reason: reason})
		return map[string]any{"verdict": string(got.Verdict), "run": transport.RunJSON(got.Run)}, got.Created, err
	})
}
