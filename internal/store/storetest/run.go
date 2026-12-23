package storetest

import (
	"context"
	"errors"
	"reflect"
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
