package feature_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The Today page's scheduled runs (07#3.8, 02#22, ERG-1639): beside the tasks, never among them.

// reportRun stores a run's first report; a case gives its id, state and times.
func reportRun(t *testing.T, client *laraveltest.Client, in domain.RunReport) {
	t.Helper()
	in.Source, in.Seq, in.Job, in.Outcome, in.ObservedAt = "sample", 1, in.RunID, new("said "+in.RunID), in.StartedAt
	if in.EndedAt != nil {
		in.ObservedAt = *in.EndedAt
	}
	if _, err := services.From(client.Context()).Core.ReportRun(client.Context(), ownerCaller, ops.RunReportInput{Report: in}); err != nil {
		t.Fatalf("ReportRun %s: %v", in.RunID, err)
	}
}

func jobs(t *testing.T, section any) []string {
	t.Helper()
	out := []string{}
	items := at(t, section, "items")
	for i := range count(t, items) {
		out = append(out, fmt.Sprint(at(t, items, i, "job")))
	}
	return out
}

func TestTodayListsOpenAndEndedRunsApartFromTheTasks(t *testing.T) {
	client := ownerOnList(t)
	now := time.Now().UTC().Truncate(time.Second)
	reportRun(t, client, domain.RunReport{RunID: "open-run", State: domain.RunRunning, StartedAt: now.Add(-time.Hour)})
	reportRun(t, client, domain.RunReport{RunID: "needs-you", State: domain.RunWaiting, StartedAt: now.Add(-2 * time.Hour)})
	reportRun(t, client, domain.RunReport{RunID: "broke", State: domain.RunFailed, StartedAt: now.Add(-time.Hour), EndedAt: &now})

	got := todayProp(t, client, url.Values{})
	runs := got["runs"]
	if open := jobs(t, at(t, runs, "open")); fmt.Sprint(open) != "[open-run needs-you]" {
		t.Errorf("open: %v", open)
	}
	if ended := jobs(t, at(t, runs, "ended")); fmt.Sprint(ended) != "[broke]" || at(t, runs, "ended_states", "failed") != float64(1) {
		t.Errorf("ended: %v", runs)
	}
	row, _ := at(t, runs, "ended", "items", 0).(map[string]any)
	if row["outcome"] != "said broke" || row["model"] != nil || row["last_reported_at"] == nil || at(t, runs, "last_report_at") == nil {
		t.Errorf("the ended run: %v", row)
	}
	for _, hidden := range []string{"run_id", "source", "reporter"} {
		if _, sent := row[hidden]; sent {
			t.Errorf("the page is sent %s, which it does not show", hidden)
		}
	}
	for _, s := range []string{"done", "active", "waiting", "asked", "next"} {
		if at(t, got, s, "total") != float64(0) {
			t.Errorf("a run is counted in %s: %v", s, got[s])
		}
	}
}

func TestARunBelongsToTheLocalDayItEndedIn(t *testing.T) {
	client := ownerOnList(t)
	started := instant(t, "2026-03-07T12:00:00Z")
	// March 8 2026 has 23 hours in New York: 05:00Z to 04:00Z.
	for id, end := range map[string]string{
		"before": "2026-03-08T04:59:59Z", "first": "2026-03-08T05:00:00Z", "last": "2026-03-09T03:59:59Z", "after": "2026-03-09T04:00:00Z",
	} {
		reportRun(t, client, domain.RunReport{RunID: id, State: domain.RunSucceeded, StartedAt: started, EndedAt: new(instant(t, end))})
	}
	reportRun(t, client, domain.RunReport{RunID: "still-open", State: domain.RunRunning, StartedAt: started})
	runs := todayProp(t, client, url.Values{"date": {"2026-03-08"}, "zone": {newYork}})["runs"]
	if got := jobs(t, at(t, runs, "ended")); fmt.Sprint(got) != "[last first]" || at(t, runs, "open") != nil {
		t.Errorf("the day's runs: %v, open %v", got, at(t, runs, "open"))
	}
}

func TestTodayCountsEveryEndedRunAndListsTheLatest(t *testing.T) {
	client := ownerOnList(t)
	day := instant(t, "2026-03-05T00:00:00Z")
	for i := range ops.PageMax + 1 { // the longer a run took, the later it ended: the end orders the list, not the start
		n := time.Duration(i) * time.Minute
		reportRun(t, client, domain.RunReport{RunID: fmt.Sprintf("run-%03d", i), State: domain.RunSucceeded, StartedAt: day.Add(-n), EndedAt: new(day.Add(n))})
	}
	runs := todayProp(t, client, url.Values{"date": {"2026-03-05"}, "zone": {"UTC"}})["runs"]
	total, listed := at(t, runs, "ended", "total"), jobs(t, at(t, runs, "ended"))
	if total != float64(ops.PageMax+1) || at(t, runs, "ended_states", "succeeded") != total {
		t.Errorf("counted %v, by end %v", total, at(t, runs, "ended_states"))
	}
	if len(listed) != 50 || listed[0] != "run-200" {
		t.Errorf("listed %d, first %v", len(listed), listed[:1])
	}
}

func TestTodaySaysWhenNoSchedulerEverReported(t *testing.T) {
	runs := todayProp(t, ownerOnList(t), url.Values{})["runs"]
	if at(t, runs, "last_report_at") != nil || at(t, runs, "open", "total") != float64(0) || at(t, runs, "ended", "total") != float64(0) {
		t.Errorf("no reports: %v", runs)
	}
}

var errRunsGone = errors.New("relation scheduled_runs is gone")

// brokenRuns is the runs store with the list of the open runs, of the ended ones, or both failing.
type brokenRuns struct {
	ops.RunStore
	open, ended bool
}

func (b brokenRuns) ListRuns(ctx context.Context, q ops.RunQuery) ([]domain.ScheduledRun, error) {
	if (b.open && q.EndedFrom == nil) || (b.ended && q.EndedFrom != nil) {
		return nil, errRunsGone
	}
	return b.RunStore.ListRuns(ctx, q)
}

// capturedLog collects what the test logs, until it ends.
func capturedLog(t *testing.T) *tests.Lines {
	t.Helper()
	sink, previous := &tests.Lines{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(sink, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return sink
}

func failuresLogged(t *testing.T, sink *tests.Lines) int {
	t.Helper()
	n := 0
	for _, line := range sink.All(t) {
		if line["level"] == "ERROR" && line["error"] == errRunsGone.Error() {
			n++
		}
	}
	return n
}

func TestAFailedReadOfTheRunsLeavesTheRestOfToday(t *testing.T) {
	const unread = "The scheduled jobs could not be loaded. []"
	for name, c := range map[string]struct {
		broken      brokenRuns
		open, ended string
		logged      int
	}{
		"both lists":     {brokenRuns{open: true, ended: true}, unread, unread, 2},
		"the open runs":  {brokenRuns{open: true}, unread, " [ended-run]", 1},
		"the ended runs": {brokenRuns{ended: true}, " [open-run]", unread, 1},
	} {
		t.Run(name, func(t *testing.T) {
			client := ownerOnList(t)
			now := time.Now().UTC().Truncate(time.Second)
			next := todayTask(t, client, domain.Input{"title": "Still listed"})
			mustDo(t, readyStep(client.Context(), services.From(client.Context()).Core, next))
			reportRun(t, client, domain.RunReport{RunID: "open-run", State: domain.RunRunning, StartedAt: now})
			reportRun(t, client, domain.RunReport{RunID: "ended-run", State: domain.RunFailed, StartedAt: now, EndedAt: &now})
			s := services.From(client.Context())
			s.Core = rebuild(t, s, func(p *ops.Ports) { c.broken.RunStore = p.Runs; p.Runs = c.broken })
			sink := capturedLog(t)

			got := todayProp(t, client, url.Values{})
			if got["problem"] != "" || at(t, got, "done", "problem") != "" || at(t, got, "next", "items", 0, "key") != next {
				t.Errorf("the rest of the page: %v", got)
			}
			for list, want := range map[string]string{"open": c.open, "ended": c.ended} {
				section := at(t, got, "runs", list)
				if is := fmt.Sprint(at(t, section, "problem"), " ", jobs(t, section)); is != want {
					t.Errorf("%s: %q, want %q", list, is, want)
				}
			}
			if logged := failuresLogged(t, sink); logged != c.logged {
				t.Errorf("%d failed reads were logged, want %d: %v", logged, c.logged, sink.All(t))
			}
		})
	}
}
