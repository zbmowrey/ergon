package flow_test

import (
	_ "embed"
	"fmt"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"go.uber.org/goleak"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
)

// TestMain fails the package when a test leaves a goroutine running (03#6 T6).
func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

// The golden of E6.2: worked by hand from 07#10 for the history of e62Tasks; no test writes it.
//
//go:embed testdata/e62.golden
var e62Golden string

// toronto counts days away from UTC (DV-11); time/tzdata makes it load anywhere.
var toronto, _ = time.LoadLocation("America/Toronto")

// at reads "2006-01-02 15:04" in Toronto, so days are counted away from UTC (DV-11).
func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, toronto)
	if err != nil {
		panic(err)
	}
	return t
}

// task builds a task from its moves, each "2006-01-02 15:04 status", the way the model keeps the
// fields: created at the first move, first_*_at at the first entry, status the last.
func task(key string, moves ...string) flow.Task {
	t := flow.Task{Key: key}
	from := domain.StatusNew
	for _, m := range moves {
		when, to := at(m[:16]), domain.Status(m[17:])
		t.Moves = append(t.Moves, flow.Move{At: when, From: from, To: to})
		firsts := map[domain.Status]**time.Time{
			domain.StatusReady: &t.FirstReadyAt, domain.StatusClaimed: &t.FirstClaimedAt,
			domain.StatusInProgress: &t.FirstStartedAt,
		}
		if p := firsts[to]; p != nil && *p == nil {
			*p = &when
		}
		from = to
	}
	t.CreatedAt, t.Status = t.Moves[0].At, from
	return t
}

// e62Tasks is E6.2's made-up history; the comments say what each task tests.
func e62Tasks() []flow.Task {
	parent := task("P", "2026-12-01 08:00 ready", "2026-12-03 12:00 done") // left out (DV-10)
	parent.Parent = true
	return []flow.Task{
		task("A", "2026-12-01 08:00 ready", "2026-12-01 09:00 claimed", "2026-12-01 09:30 in_progress",
			"2026-12-01 11:00 in_review", "2026-12-01 12:00 done"),
		// done, reopened and done again in the period: counted once, at its last entry
		task("B", "2026-11-30 10:00 inbox", "2026-11-30 12:00 ready", "2026-12-02 09:00 claimed",
			"2026-12-02 10:00 in_progress", "2026-12-02 16:00 done", "2026-12-02 17:00 ready",
			"2026-12-03 09:00 claimed", "2026-12-03 09:15 in_progress", "2026-12-03 10:15 done"),
		task("C", "2026-12-01 10:00 inbox", "2026-12-01 11:00 done"), // closed by hand: no cycle time
		task("D", "2026-12-02 08:00 ready", "2026-12-02 09:00 dropped"),
		task("E", "2026-12-01 13:00 ready", "2026-12-01 14:00 claimed", "2026-12-01 14:10 in_progress"),
		// reopened after the period: still done at its end
		task("F", "2026-12-02 12:00 ready", "2026-12-02 12:30 claimed", "2026-12-02 13:00 in_progress",
			"2026-12-03 15:00 done", "2026-12-04 09:00 ready"),
		// done, then reopened in the period: not done
		task("G", "2026-12-01 15:00 ready", "2026-12-01 15:30 claimed", "2026-12-01 16:00 in_progress",
			"2026-12-01 18:00 done", "2026-12-03 08:00 ready", "2026-12-03 08:30 claimed"),
		// done at 23:30 in Toronto, 04:30 UTC the next day
		task("H", "2026-12-03 20:00 ready", "2026-12-03 20:30 claimed", "2026-12-03 21:00 in_progress",
			"2026-12-03 23:30 done"),
		task("I", "2026-11-29 10:00 ready", "2026-11-29 11:00 claimed", "2026-11-29 11:30 in_progress",
			"2026-11-30 20:00 done"), // before the period
		parent,
	}
}

// TestE62FlowNumbersGolden: E6.2, the flow numbers of a fixed history equal those worked by hand
// from 07#10.
func TestE62FlowNumbersGolden(t *testing.T) {
	t.Parallel()
	p := flow.Period{First: at("2026-12-01 00:00"), Days: 3, Location: toronto}
	got := render(flow.Summarize(e62Tasks(), p, at("2026-12-04 12:00"), 5), p)
	if got != e62Golden {
		t.Errorf("the summary differs from its golden\n--- got\n%s\n--- want\n%s", got, e62Golden)
	}
}

func render(s flow.Summary, p flow.Period) string {
	var b strings.Builder
	line := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	line("period %s, %d days, %s", p.First.Format(time.DateOnly), p.Days, p.Location)
	line("done %d: %s", len(s.Done), strings.Join(s.Done, " "))
	line("dropped %d: %s", len(s.Dropped), strings.Join(s.Dropped, " "))
	line("closed without an attempt: %s", strings.Join(s.ClosedWithoutAttempt, " "))
	for _, d := range s.Days {
		line("day %s: done %s, wip %s", d.Start.Format(time.DateOnly), counted(d.Done), counted(d.WIP))
	}
	line("lead: %s", stat(s.Lead))
	line("cycle: %s", stat(s.Cycle))
	line("wait before work: %s", stat(s.Wait))
	var wip []string
	for _, st := range statuses {
		if x, ok := s.TimeInStatus[st]; ok {
			line("in %s: %s", st, stat(x))
		}
		if n := s.WIPNow[st]; n > 0 {
			wip = append(wip, fmt.Sprintf("%s %d", st, n))
		}
	}
	line("wip now: %s; active %d", strings.Join(wip, ", "), s.ActiveWIP)
	return b.String()
}

var statuses = []domain.Status{
	domain.StatusInbox, domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress,
	domain.StatusNeedsOwner, domain.StatusBlocked, domain.StatusInReview, domain.StatusDone,
	domain.StatusDropped,
}

func counted(keys []string) string {
	if len(keys) == 0 {
		return "0"
	}
	return fmt.Sprintf("%d (%s)", len(keys), strings.Join(keys, " "))
}

func stat(x flow.Stat) string {
	keys := strings.Join(x.Keys, " ")
	if x.TooFew {
		return fmt.Sprintf("too few (n = %d) (%s)", x.N, keys)
	}
	return fmt.Sprintf("n %d, median %s, p85 %s (%s)", x.N, x.Median, x.P85, keys)
}

// W6-08: WIPKeys names the leaf tasks WIPNow counts, by status, so the Flow page links each count to
// exactly its tasks (O-20 criterion 3); a parent is in neither.
func TestWIPKeysAreTheTasksWIPNowCounts(t *testing.T) {
	now := at("2026-12-10 12:00")
	tasks := []flow.Task{
		{Key: "A-1", Status: domain.StatusInProgress, CreatedAt: now.Add(-time.Hour)},
		{Key: "A-2", Status: domain.StatusInProgress, CreatedAt: now.Add(-time.Hour)},
		{Key: "A-3", Status: domain.StatusReady, CreatedAt: now.Add(-time.Hour)},
		{Key: "A-4", Status: domain.StatusInProgress, CreatedAt: now.Add(-time.Hour), Parent: true},
		{Key: "A-5", Status: domain.StatusDone, CreatedAt: now.Add(-time.Hour)},
	}
	s := flow.Summarize(tasks, flow.Period{First: now, Days: 1, Location: toronto}, now, 5)
	if got := strings.Join(s.WIPKeys[domain.StatusInProgress], ","); got != "A-1,A-2" || s.WIPNow[domain.StatusInProgress] != 2 {
		t.Errorf("in progress: keys %q, count %d; want A-1,A-2 and 2 (the parent is not counted)", got, s.WIPNow[domain.StatusInProgress])
	}
	if got := s.WIPKeys[domain.StatusReady]; len(got) != 1 || got[0] != "A-3" {
		t.Errorf("ready keys %v, want [A-3]", got)
	}
	if _, ok := s.WIPKeys[domain.StatusDone]; ok {
		t.Error("a closed task is not work in progress")
	}
}
