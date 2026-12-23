package ops_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Scheduled runs at the core (02#22, ERG-1637). Every name here is made up.

// scheduler is an actor that may report and nothing else.
func scheduler(t *testing.T, h harness.Core, n uint64) domain.Caller {
	t.Helper()
	a := harness.Agent(n)
	a.Capabilities = []domain.Capability{domain.CapReport}
	if err := h.Store.PutActor(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	return domain.Caller{ActorID: a.ID, Surface: domain.SurfaceAPI}
}

func sampleReport(seq int64, state domain.RunState) domain.RunReport {
	seen := harness.Epoch.Add(time.Duration(seq) * time.Minute)
	r := domain.RunReport{Source: "sched-a", RunID: "run-1", Seq: seq, Job: "sample-job", State: state, StartedAt: harness.Epoch, ObservedAt: seen}
	if state.Ended() {
		r.EndedAt = &seen
	}
	return r
}

func report(t *testing.T, core *ops.Core, c domain.Caller, r domain.RunReport) ops.RunReported {
	t.Helper()
	got, err := core.ReportRun(context.Background(), c, ops.RunReportInput{Report: r})
	if err != nil {
		t.Fatalf("run.report seq %d: %v", r.Seq, err)
	}
	return got
}

// TestReportRunOutlivesKeysAndRestarts: a backlog sent again days later, to a new process, in any
// order, answers with the ended run and changes nothing.
func TestReportRunOutlivesKeysAndRestarts(t *testing.T) {
	var ports ops.Ports
	h := harness.NewCore(t, func(p *ops.Ports) { ports = *p })
	c := scheduler(t, h, 5)
	c.IdempotencyKey = "run-1-1"
	first := report(t, h.Core, c, sampleReport(1, domain.RunRunning))
	c.IdempotencyKey = "run-1-3"
	ended := report(t, h.Core, c, sampleReport(3, domain.RunSucceeded))
	if !first.Created || first.Verdict != domain.RunApplied || ended.Created || ended.Run.ID != first.Run.ID || ended.Run.State != domain.RunSucceeded {
		t.Fatalf("first %+v, ended %+v", first, ended)
	}
	before, _ := h.Store.HighWaterSeq(context.Background())

	h.Clock.Advance(2 * ops.IdempotencyRetention)
	restarted, err := ops.New(ports)
	if err != nil {
		t.Fatal(err)
	}
	for _, again := range []struct {
		key  string
		in   domain.RunReport
		want domain.RunVerdict
	}{
		{"run-1-3", sampleReport(3, domain.RunSucceeded), domain.RunDuplicate},
		{"run-1-2", sampleReport(2, domain.RunWaiting), domain.RunStale},
		{"run-1-1", sampleReport(1, domain.RunRunning), domain.RunStale},
		{"run-1-4", sampleReport(4, domain.RunRunning), domain.RunEnded},
	} {
		c.IdempotencyKey = again.key
		if got := report(t, restarted, c, again.in); got.Verdict != again.want || !reflect.DeepEqual(got.Run, ended.Run) {
			t.Errorf("%s again: %s %+v", again.key, got.Verdict, got.Run)
		}
	}
	if after, _ := h.Store.HighWaterSeq(context.Background()); after != before || before != 2 {
		t.Errorf("%d events, then %d; want one for each of the two changes", before, after)
	}
}

// TestReportRunMovesNoTask: a reported run is in no count, queue or claim, its event names no task,
// and a report that says "still so" writes no event but is heard.
func TestReportRunMovesNoTask(t *testing.T) {
	h, ctx := harness.NewCore(t), context.Background()
	c := scheduler(t, h, 5)
	if _, err := h.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "a task"}}); err != nil {
		t.Fatal(err)
	}
	before, err := h.SummarizeFlow(ctx, ownerCaller, ops.FlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	report(t, h.Core, c, sampleReport(1, domain.RunRunning))
	h.Clock.Advance(time.Minute)
	still := report(t, h.Core, c, sampleReport(2, domain.RunRunning))
	if still.Verdict != domain.RunApplied || !still.Run.LastReportedAt.After(still.Run.FirstReportedAt) {
		t.Errorf("still running: %+v", still)
	}
	if after, flowErr := h.SummarizeFlow(ctx, ownerCaller, ops.FlowQuery{}); flowErr != nil || !reflect.DeepEqual(after, before) {
		t.Errorf("the counts moved:\n got %+v %v\nwant %+v", after, flowErr, before)
	}
	events, err := h.Store.Events(ctx, ops.EventQuery{After: 1, Through: 9, Limit: 9})
	if err != nil || len(events) != 1 || events[0].Entity != domain.EntityRun || events[0].TaskID != nil || events[0].AttemptID != nil {
		t.Errorf("events: %+v %v", events, err)
	}
	if open, err := h.Store.OpenAttempts(ctx, nil); err != nil || len(open) != 0 {
		t.Errorf("attempts: %+v %v", open, err)
	}
}

// TestListRunsPagesAndSaysHowOld: newest start first, page by page; the last report is the source's,
// whatever the other filters keep, by Ergon's clock (RU-6).
func TestListRunsPagesAndSaysHowOld(t *testing.T) {
	h := harness.NewCore(t)
	c := scheduler(t, h, 5)
	list := func(in ops.RunList) ops.RunPage {
		got, err := h.ListRuns(context.Background(), ownerCaller, in)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for i, id := range []string{"run-1", "run-2", "run-3"} {
		in := sampleReport(1, domain.RunRunning)
		in.RunID, in.StartedAt = id, in.StartedAt.Add(time.Duration(i)*time.Second)
		report(t, h.Core, c, in)
		h.Clock.Advance(time.Hour)
	}
	src := "sched-a"
	first := list(ops.RunList{Source: &src, Limit: 2})
	if len(first.Runs) != 2 || first.Runs[0].RunID != "run-3" || !first.More || first.LastReport == nil || first.AsOf.Sub(*first.LastReport) != time.Hour {
		t.Errorf("first page: %+v", first)
	}
	if got := list(ops.RunList{Cursor: first.Runs[1].ID.String(), Limit: 2}); len(got.Runs) != 1 || got.Runs[0].RunID != "run-1" || got.More {
		t.Errorf("second page: %+v", got)
	}
}

// TestListRunsLastReport: it is any report of the source, whatever the state filter keeps.
func TestListRunsLastReport(t *testing.T) {
	h := harness.NewCore(t)
	report(t, h.Core, scheduler(t, h, 5), sampleReport(1, domain.RunRunning))
	for source, want := range map[string]bool{"sched-a": true, "sched-b": false} {
		got, err := h.ListRuns(context.Background(), ownerCaller, ops.RunList{Source: &source, States: []domain.RunState{domain.RunFailed}})
		if err != nil || len(got.Runs) != 0 || (got.LastReport != nil) != want {
			t.Errorf("%s: %+v %v", source, got, err)
		}
	}
}

// TestListRunsRefuses: a page, cursor or state that is not valid, and a caller that only reports.
func TestListRunsRefuses(t *testing.T) {
	h := harness.NewCore(t)
	c := scheduler(t, h, 5)
	for _, bad := range []ops.RunList{{Limit: ops.PageMax + 1}, {Cursor: "walk"}, {Cursor: harness.CountingID(999).String()}, {States: []domain.RunState{"claimed"}}} {
		if _, err := h.ListRuns(context.Background(), ownerCaller, bad); !isCode(err, domain.CodeValidationFailed) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if _, err := h.ListRuns(context.Background(), c, ops.RunList{}); !isCode(err, domain.CodeForbidden) {
		t.Errorf("a reporter read the runs: %v", err)
	}
}

// TestReportRunKeepsSchedulersApart: one run id in two sources, or from two reporters, is as many
// runs; within one, another job under it is refused.
func TestReportRunKeepsSchedulersApart(t *testing.T) {
	h := harness.NewCore(t)
	a, b := scheduler(t, h, 5), scheduler(t, h, 6)
	in := sampleReport(1, domain.RunRunning)
	one, two := report(t, h.Core, a, in), report(t, h.Core, b, in)
	in.Source = "sched-b"
	if three := report(t, h.Core, a, in); !one.Created || !two.Created || !three.Created {
		t.Errorf("runs were shared: %+v %+v %+v", one, two, three)
	}
	in.Seq, in.Job = 2, "other-job"
	if _, err := h.ReportRun(context.Background(), a, ops.RunReportInput{Report: in}); !isCode(err, domain.CodeIdempotencyConflict) {
		t.Errorf("another job under a known run id: %v", err)
	}
}
