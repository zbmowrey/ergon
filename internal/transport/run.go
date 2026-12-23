package transport

import (
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// runRow is a run on the wire: the fields of 02#22 by name, null for none.
type runRow struct {
	ID              string  `json:"id"`
	Reporter        string  `json:"reporter"`
	Source          string  `json:"source"`
	RunID           string  `json:"run_id"`
	Seq             int64   `json:"seq"`
	Job             string  `json:"job"`
	Title           *string `json:"title"`
	Model           *string `json:"model"`
	State           string  `json:"state"`
	StartedAt       any     `json:"started_at"`
	EndedAt         any     `json:"ended_at"`
	ObservedAt      any     `json:"observed_at"`
	Outcome         *string `json:"outcome"`
	FirstReportedAt any     `json:"first_reported_at"`
	LastReportedAt  any     `json:"last_reported_at"`
}

// RunJSON is r on the wire.
func RunJSON(r domain.ScheduledRun) any {
	row := runRow{
		ID: r.ID.String(), Reporter: r.Reporter.String(), Source: r.Source, RunID: r.RunID, Seq: r.Seq, Job: r.Job,
		Title: r.Title, Model: r.Model, State: string(r.State), StartedAt: wire(r.StartedAt), ObservedAt: wire(r.ObservedAt),
		Outcome: r.Outcome, FirstReportedAt: wire(r.FirstReportedAt), LastReportedAt: wire(r.LastReportedAt),
	}
	if r.EndedAt != nil {
		row.EndedAt = wire(*r.EndedAt)
	}
	return row
}

// RunPageJSON is run.list's answer: the page, Ergon's clock at the read, and when the last report
// came with its age in whole seconds, both null when none ever did.
func RunPageJSON(p ops.RunPage) map[string]any {
	items := make([]any, 0, len(p.Runs))
	for _, r := range p.Runs {
		items = append(items, RunJSON(r))
	}
	out := map[string]any{"items": items, "next_cursor": nil, "as_of": wire(p.AsOf), "last_report_at": nil, "last_report_age_seconds": nil}
	if p.More {
		out["next_cursor"] = p.Runs[len(p.Runs)-1].ID.String()
	}
	if p.LastReport != nil {
		out["last_report_at"] = wire(*p.LastReport)
		out["last_report_age_seconds"] = max(0, int64(p.AsOf.Sub(*p.LastReport).Seconds()))
	}
	return out
}

// ParseRunList reads run.list's query; the error is a *ParamError.
func ParseRunList(values map[string][]string) (ops.RunList, error) {
	p := &listParser{values: values}
	in := ops.RunList{
		Source: p.one("source"), States: enumWords[domain.RunState](p, "state", "run_state"),
		EndedFrom: p.time("ended_from"), EndedBefore: p.time("ended_before"), Cursor: deref(p.one("cursor")),
	}
	if s := p.one(argLimit); s != nil {
		n, err := strconv.ParseInt(*s, 10, 32)
		if err != nil {
			p.bad(argLimit, domain.FieldWrongType, mustBeWhole)
		}
		in.Limit = int(n)
	}
	return in, p.err
}
