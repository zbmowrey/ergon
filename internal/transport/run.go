package transport

import "github.com/zbmowrey/ergon/internal/core/domain"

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
