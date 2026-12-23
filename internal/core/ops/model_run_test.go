package ops_test

import (
	"context"
	"reflect"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// runReport is run.report in the model (TS-2, 02#22): two run ids reported in any order. The run is
// what the domain's rule makes of the stored one, and only a change of it writes an event.
func (m *model) runReport(rt *rapid.T) {
	c := setupCaller(rt)
	in := sampleReport(rapid.Int64Range(0, 6).Draw(rt, "seq"), rapid.SampledFrom(domain.RunStates()).Draw(rt, "state"))
	in.RunID = rapid.SampledFrom([]string{"run-1", "run-2"}).Draw(rt, "run id")
	pre := m.written()
	got, err := m.h.ReportRun(context.Background(), c, ops.RunReportInput{Report: in})
	code := m.admits(rt, c, domain.CapReport)
	if code == "" {
		code = codeOf(domain.CheckRunReport(in))
	}
	var before *domain.ScheduledRun
	if r, ok := m.runs[in.RunID]; ok { // the owner is the one caller that may report
		before = &r
	}
	want, verdict, clash := domain.ApplyRunReport(before, in, c.ActorID, got.Run.ID, m.h.Clock.Now())
	if code == "" {
		code = codeOf(clash)
	}
	if code != "" {
		refusedWith(rt, "run.report", err, code)
		m.nothingWritten(rt, pre, "a refused run.report")
		return
	}
	if err != nil || got.Verdict != verdict || !reflect.DeepEqual(got.Run, want) {
		rt.Fatalf("run.report answered %+v (error %v); want %s %+v", got, err, verdict, want)
	}
	if len(domain.RunChanges(before, want)) > 0 {
		m.oneEvent(rt, pre, ops.OpRunReport, domain.EntityRun)
	} else {
		m.nothingWritten(rt, pre, "a run.report that changes nothing")
	}
	m.runs[in.RunID] = want
}
