package storetest

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var runCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"RunRoundTripsAndMovesOn", runRoundTrip},
	{"RunNeverGoesBack", runNeverBack},
	{"RunIsOnePerReporterSourceAndID", runUnique},
	{"RunsAreListedNewestStartFirstInPages", runPages},
	{"RunTextsAreRedacted", runRedacted},
	{"RunReportWithANULIsRefused", runNUL},
}

// aRun is a made-up run of source, started n minutes after at; ended when state is an end.
func aRun(source, id string, n int, state domain.RunState) domain.ScheduledRun {
	start := at.Add(time.Duration(n) * time.Minute)
	r := domain.ScheduledRun{
		ID: uuid.Must(uuid.NewV7()), Reporter: domain.OwnerActorID(), FirstReportedAt: start, LastReportedAt: start,
		Source: source, RunID: id, Seq: 1, Job: "sample-job", State: state, StartedAt: start, ObservedAt: start,
	}
	if state.Ended() {
		r.EndedAt = new(start.Add(time.Second))
	}
	return r
}

func putRuns(t *testing.T, s Subject, runs ...domain.ScheduledRun) error {
	t.Helper()
	return unit(t, s, func(ctx context.Context) error {
		if err := s.Runs.LockRuns(ctx); err != nil {
			return err
		}
		for _, r := range runs {
			if err := s.Runs.PutRun(ctx, r); err != nil {
				return err
			}
		}
		return nil
	})
}

func runRoundTrip(t *testing.T, s Subject) {
	ctx := context.Background()
	r := aRun("sched-a", "run-1", 0, domain.RunRunning)
	if _, err := s.Runs.Run(ctx, r.ID); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("Run of an unknown id: %v", err)
	}
	if _, err := s.Runs.LastRunReport(ctx, nil); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("LastRunReport with no runs: %v", err)
	}
	if err := putRuns(t, s, r); err != nil {
		t.Fatalf("PutRun: %v", err)
	}
	after := r
	after.Seq, after.State, after.Title, after.Model, after.Outcome = 2, domain.RunFailed, new("Sample"), new("model-x"), new("It broke")
	after.EndedAt, after.ObservedAt, after.LastReportedAt = new(at.Add(time.Hour)), at.Add(time.Hour), at.Add(2*time.Hour)
	if err := putRuns(t, s, after); err != nil {
		t.Fatalf("PutRun again: %v", err)
	}
	if got, err := s.Runs.FindRun(ctx, r.Reporter, "sched-a", "run-1"); err != nil || !reflect.DeepEqual(got, after) {
		t.Errorf("FindRun:\n got %+v %v\nwant %+v", got, err, after)
	}
	for _, source := range []*string{nil, new("sched-a")} {
		if got, err := s.Runs.LastRunReport(ctx, source); err != nil || !got.Equal(after.LastReportedAt) {
			t.Errorf("LastRunReport: %v %v", got, err)
		}
	}
	if _, err := s.Runs.LastRunReport(ctx, new("sched-b")); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("LastRunReport of another source: %v", err)
	}
}

// runNeverBack: whatever the core asks, a stored run takes no older seq and no change after its end.
func runNeverBack(t *testing.T, s Subject) {
	open, ended := aRun("sched-a", "open", 0, domain.RunWaiting), aRun("sched-a", "ended", 0, domain.RunSucceeded)
	open.Seq = 5
	older, later := open, ended
	older.Seq, older.State = 4, domain.RunRunning
	later.Seq, later.State, later.EndedAt = 9, domain.RunRunning, nil
	if err := putRuns(t, s, open, ended, older, later); err != nil {
		t.Fatalf("PutRun: %v", err)
	}
	for _, want := range []domain.ScheduledRun{open, ended} {
		if got, err := s.Runs.Run(context.Background(), want.ID); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("run %s moved:\n got %+v %v\nwant %+v", want.RunID, got, err, want)
		}
	}
}

func runUnique(t *testing.T, s Subject) {
	first := aRun("sched-a", "run-1", 0, domain.RunRunning)
	elsewhere, other := aRun("sched-b", "run-1", 0, domain.RunRunning), aRun("sched-a", "run-1", 0, domain.RunRunning)
	other.Reporter = domain.SmokeActorID()
	if err := putRuns(t, s, first, elsewhere, other); err != nil {
		t.Fatalf("one run id in two sources and by two reporters: %v", err)
	}
	if err := putRuns(t, s, aRun("sched-a", "run-1", 9, domain.RunRunning)); err == nil {
		t.Error("a second row of one run was stored")
	}
}

// runRedacted: E-7 and RU-7 on a run that ended and one still open. The text leaves the row and the
// events, everything else of the run stays, and later reports do not bring it back.
func runRedacted(t *testing.T, s Subject) {
	ctx, r := context.Background(), newRig(t, s)
	r.caller.ActorID = domain.OwnerActorID()
	for _, run := range []domain.ScheduledRun{aRun("sched-a", "open", 0, domain.RunRunning), aRun("sched-a", "ended", 0, domain.RunFailed)} {
		want := redactedRun(t, s, r, run.RunReport)
		if got, err := s.Runs.Run(ctx, want.ID); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("redacted:\n got %+v %v\nwant %+v", got, err, want)
		}
	}
	page, err := r.core.ListEvents(ctx, r.caller, ops.EventFilter{})
	if err != nil || len(page.Events) != 10 || slices.ContainsFunc(page.Events, holdsPrivate) {
		t.Errorf("%d events (%v), want 10 without the text: %+v", len(page.Events), err, page.Events)
	}
	if err = unit(t, s, func(ctx context.Context) error {
		return s.Runs.RedactRun(ctx, aRun("sched-a", "none", 0, domain.RunLost))
	}); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("RedactRun of an unknown run: %v", err)
	}
}

const private = "private-by-mistake"

func holdsPrivate(e domain.Event) bool {
	return e.Reason != nil && *e.Reason == private || slices.ContainsFunc(e.Changes, func(c domain.Change) bool {
		return bytes.Contains(c.Before, []byte(private)) || bytes.Contains(c.After, []byte(private))
	})
}

// redactedRun reports in with private texts, redacts each, reports them once more with the next seq,
// and returns the run as it should then stand.
func redactedRun(t *testing.T, s Subject, r rig, in domain.RunReport) domain.ScheduledRun {
	t.Helper()
	ctx := context.Background()
	in.Job, in.Title, in.Model, in.Outcome = private, new(private), new(private), new(private)
	in.ObservedAt = in.StartedAt.Add(time.Minute)
	was, err := r.core.ReportRun(ctx, r.caller, ops.RunReportInput{Report: in, Reason: new(private)})
	if err != nil {
		t.Fatalf("run.report: %v", err)
	}
	for _, field := range []string{"job", "title", "model", "outcome"} {
		got, rerr := r.core.Redact(ctx, r.caller, ops.RedactInput{Entity: domain.EntityRun, ID: was.Run.ID.String(), Field: field, Reason: new("by mistake")})
		if high, _ := s.Events.HighWaterSeq(ctx); rerr != nil || got.EventSeq != high || got.ID != was.Run.ID {
			t.Fatalf("redact %s: %+v %v", field, got, rerr)
		}
	}
	in.Seq++
	if _, err = r.core.ReportRun(ctx, r.caller, ops.RunReportInput{Report: in}); err != nil {
		t.Errorf("a report after the redaction: %v", err)
	}
	want, marker := was.Run, new(domain.RedactedMarker)
	want.Job, want.Title, want.Model, want.Outcome = *marker, marker, marker, marker
	if !want.State.Ended() {
		want.Seq++
	}
	return want
}

// runNUL: a character PostgreSQL cannot store is the caller's fault on every store, never a server
// error its scheduler would repeat.
func runNUL(t *testing.T, s Subject) {
	r := newRig(t, s)
	r.caller.ActorID = domain.OwnerActorID()
	titled, reasoned := aRun("sched-a", "nul", 0, domain.RunRunning).RunReport, aRun("sched-a", "nul", 0, domain.RunRunning).RunReport
	titled.Title = new("a\x00b")
	for _, in := range []ops.RunReportInput{{Report: titled}, {Report: reasoned, Reason: new("a\x00b")}} {
		_, err := r.core.ReportRun(context.Background(), r.caller, in)
		if ref, ok := domain.RefusalOf(err); !ok || ref.Code != domain.CodeValidationFailed || ref.Fields[0].Code != domain.FieldMalformed {
			t.Errorf("a NUL: %v; want validation_failed, malformed", err)
		}
	}
}

func runPages(t *testing.T, s Subject) {
	a, b := aRun("sched-a", "a", 1, domain.RunSucceeded), aRun("sched-a", "b", 2, domain.RunRunning)
	c, d := aRun("sched-b", "c", 2, domain.RunLost), aRun("sched-a", "d", 3, domain.RunWaiting)
	if err := putRuns(t, s, c, a, d, b); err != nil {
		t.Fatalf("PutRun: %v", err)
	}
	for name, p := range map[string]struct {
		q    ops.RunQuery
		want []domain.ScheduledRun
	}{
		"all, a tie by id":  {ops.RunQuery{Limit: 9}, []domain.ScheduledRun{d, c, b, a}},
		"first page":        {ops.RunQuery{Limit: 2}, []domain.ScheduledRun{d, c}},
		"next page":         {ops.RunQuery{After: &c, Limit: 2}, []domain.ScheduledRun{b, a}},
		"source and states": {ops.RunQuery{Source: new("sched-a"), States: []domain.RunState{domain.RunRunning, domain.RunWaiting}, Limit: 9}, []domain.ScheduledRun{d, b}},
		"ended from":        {ops.RunQuery{EndedFrom: c.EndedAt, Limit: 9}, []domain.ScheduledRun{c}},
		"ended before":      {ops.RunQuery{EndedBefore: c.EndedAt, Limit: 9}, []domain.ScheduledRun{a}},
	} {
		if got, err := s.Runs.ListRuns(context.Background(), p.q); err != nil || !reflect.DeepEqual(got, p.want) {
			t.Errorf("%s:\n got %+v %v\nwant %+v", name, got, err, p.want)
		}
	}
}
