package domain_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

var runStart = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

func runReport(seq int64, state domain.RunState) domain.RunReport {
	r := domain.RunReport{
		Source: "sched-a", RunID: "run-1", Seq: seq, Job: "sample-job", State: state,
		StartedAt: runStart, ObservedAt: runStart.Add(time.Duration(seq) * time.Minute),
	}
	if state.Ended() {
		r.EndedAt = new(r.ObservedAt)
	}
	return r
}

func applyRun(t *testing.T, before *domain.ScheduledRun, in domain.RunReport) (domain.ScheduledRun, domain.RunVerdict) {
	t.Helper()
	after, verdict, err := domain.ApplyRunReport(before, in, domain.OwnerActorID(), uuid.MustParse("00000000-0000-4000-8000-0000000000a1"), runStart.Add(time.Hour))
	if err != nil {
		t.Fatalf("ApplyRunReport(seq %d, %s): %v", in.Seq, in.State, err)
	}
	return after, verdict
}

func TestCheckRunReport(t *testing.T) {
	long := strings.Repeat("x", 501)
	for name, c := range map[string]struct {
		change func(*domain.RunReport)
		field  string
	}{
		"valid":                 {func(*domain.RunReport) {}, ""},
		"source not a slug":     {func(r *domain.RunReport) { r.Source = "Sched A" }, "source"},
		"no run id":             {func(r *domain.RunReport) { r.RunID = "" }, "run_id"},
		"run id with a space":   {func(r *domain.RunReport) { r.RunID = "a b" }, "run_id"},
		"run id not ASCII":      {func(r *domain.RunReport) { r.RunID = "é" }, "run_id"},
		"run id too long":       {func(r *domain.RunReport) { r.RunID = long }, "run_id"},
		"seq zero":              {func(r *domain.RunReport) { r.Seq = 0 }, "seq"},
		"no job":                {func(r *domain.RunReport) { r.Job = "" }, "job"},
		"NUL in the job":        {func(r *domain.RunReport) { r.Job = "a\x00b" }, "job"},
		"NUL in the outcome":    {func(r *domain.RunReport) { r.Outcome = new("a\x00") }, "outcome"},
		"title of two lines":    {func(r *domain.RunReport) { r.Title = new("a\nb") }, "title"},
		"model too long":        {func(r *domain.RunReport) { r.Model = &long }, "model"},
		"outcome too long":      {func(r *domain.RunReport) { r.Outcome = &long }, "outcome"},
		"unknown state":         {func(r *domain.RunReport) { r.State = "claimed" }, "state"},
		"no start":              {func(r *domain.RunReport) { r.StartedAt = time.Time{} }, "started_at"},
		"end while running":     {func(r *domain.RunReport) { r.EndedAt = &r.ObservedAt }, "ended_at"},
		"ended without a time":  {func(r *domain.RunReport) { r.State = domain.RunLost }, "ended_at"},
		"no observation":        {func(r *domain.RunReport) { r.ObservedAt = time.Time{} }, "observed_at"},
		"observed before start": {func(r *domain.RunReport) { r.ObservedAt = runStart.Add(-time.Second) }, "observed_at"},
		"ended before start": {func(r *domain.RunReport) {
			r.State, r.EndedAt = domain.RunFailed, new(runStart.Add(-time.Second))
		}, "ended_at"},
		"observed before the end": {func(r *domain.RunReport) {
			r.State, r.EndedAt = domain.RunFailed, new(r.ObservedAt.Add(time.Second))
		}, "observed_at"},
	} {
		t.Run(name, func(t *testing.T) {
			in := runReport(1, domain.RunRunning)
			c.change(&in)
			err := domain.CheckRunReport(in)
			if c.field == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			ref, ok := domain.RefusalOf(err)
			if !ok || ref.Code != domain.CodeValidationFailed || len(ref.Fields) != 1 || ref.Fields[0].Field != c.field {
				t.Fatalf("got %v, want one problem in %s", err, c.field)
			}
		})
	}
}

// TestApplyRunReportOrder: whatever order the reports arrive in, the run ends as the highest seq
// before its end says, and an end stays.
func TestApplyRunReportOrder(t *testing.T) {
	running, waiting, done := runReport(1, domain.RunRunning), runReport(2, domain.RunWaiting), runReport(3, domain.RunSucceeded)
	for _, order := range [][]domain.RunReport{
		{running, waiting, done},
		{running, done, waiting},
		{waiting, running, done},
		{waiting, done, running},
		{done, running, waiting},
		{done, waiting, running},
	} {
		var run *domain.ScheduledRun
		for _, in := range order {
			after, verdict := applyRun(t, run, in)
			if run != nil && (in.Seq < run.Seq) != (verdict == domain.RunStale) {
				t.Errorf("seq %d after %d: %s", in.Seq, run.Seq, verdict)
			}
			run = &after
		}
		if run.State != domain.RunSucceeded || run.Seq != 3 || !run.EndedAt.Equal(*done.EndedAt) {
			t.Errorf("ended as %+v", run)
		}
	}
}

func TestApplyRunReportKeepsAnEnd(t *testing.T) {
	ended, _ := applyRun(t, nil, runReport(3, domain.RunFailed))
	for _, state := range domain.RunStates() {
		after, verdict := applyRun(t, &ended, runReport(4, state))
		if verdict != domain.RunEnded || !reflect.DeepEqual(after, ended) {
			t.Errorf("a later %s moved an ended run: %s %+v", state, verdict, after)
		}
	}
	if again, verdict := applyRun(t, &ended, runReport(3, domain.RunFailed)); verdict != domain.RunDuplicate || !reflect.DeepEqual(again, ended) {
		t.Errorf("the same report again: %s %+v", verdict, again)
	}
}

func TestApplyRunReportRefusesACollision(t *testing.T) {
	before, _ := applyRun(t, nil, runReport(2, domain.RunRunning))
	for name, change := range map[string]func(*domain.RunReport){
		"same seq, other state":       func(r *domain.RunReport) { r.State = domain.RunWaiting },
		"same seq, other observation": func(r *domain.RunReport) { r.ObservedAt = r.ObservedAt.Add(time.Second) },
		"another job":                 func(r *domain.RunReport) { r.Seq, r.Job = 3, "other-job" },
		"another start, older seq":    func(r *domain.RunReport) { r.Seq, r.StartedAt = 1, runStart.Add(-time.Hour) },
	} {
		in := runReport(2, domain.RunRunning)
		change(&in)
		_, _, err := domain.ApplyRunReport(&before, in, domain.OwnerActorID(), uuid.Nil, runStart)
		if ref, ok := domain.RefusalOf(err); !ok || ref.Code != domain.CodeIdempotencyConflict {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestApplyRunReportStoresUTC(t *testing.T) {
	in := runReport(1, domain.RunSucceeded)
	zone := time.FixedZone("", -5*3600)
	in.StartedAt, in.EndedAt = in.StartedAt.In(zone), new(in.EndedAt.In(zone).Add(time.Nanosecond))
	got, _ := applyRun(t, nil, in)
	if got.StartedAt.Location() != time.UTC || !got.EndedAt.Equal(runStart.Add(time.Minute)) || got.EndedAt.Location() != time.UTC {
		t.Errorf("stored %v to %v", got.StartedAt, got.EndedAt)
	}
}

// TestApplyRunReportKeepsARedaction: after a redaction the scheduler goes on as before, and no
// report brings a text back or reads as a collision (RU-7), a text that was null when redacted too.
func TestApplyRunReportKeepsARedaction(t *testing.T) {
	in := runReport(1, domain.RunRunning)
	in.Title = new("private")
	run, _ := applyRun(t, nil, in)
	run = domain.RedactRun(domain.RedactRun(domain.RedactRun(run, "job"), "title"), "outcome")
	if again, verdict := applyRun(t, &run, in); verdict != domain.RunDuplicate || !reflect.DeepEqual(again, run) {
		t.Errorf("the same report again: %s %+v", verdict, again)
	}
	in.Seq, in.State, in.Outcome = 2, domain.RunWaiting, new("Asks for a yes")
	after, verdict := applyRun(t, &run, in)
	if verdict != domain.RunApplied || after.Job != domain.RedactedMarker || *after.Title != domain.RedactedMarker || *after.Outcome != domain.RedactedMarker {
		t.Errorf("a later report: %s %+v", verdict, after)
	}
	in.StartedAt = in.StartedAt.Add(-time.Hour)
	if _, _, err := domain.ApplyRunReport(&run, in, domain.OwnerActorID(), uuid.Nil, runStart); err == nil {
		t.Error("another start under a redacted job was taken")
	}
}

func TestRunChanges(t *testing.T) {
	in := runReport(1, domain.RunRunning)
	in.Title, in.Outcome = new("Sample"), new("All well")
	first, _ := applyRun(t, nil, in)
	if got := domain.RunChanges(nil, first); len(got) != 5 {
		t.Errorf("a new run records its five set fields, never its title or outcome: %+v", got)
	}
	still, _ := applyRun(t, &first, runReport(2, domain.RunRunning))
	if got := domain.RunChanges(&first, still); len(got) != 0 {
		t.Errorf("still running: %+v", got)
	}
	ended, _ := applyRun(t, &still, runReport(3, domain.RunLost))
	if got := domain.RunChanges(&still, ended); len(got) != 2 || got[0].Field != "state" || got[1].Field != "ended_at" {
		t.Errorf("ended: %+v", got)
	}
}
