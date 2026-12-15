package flow_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
)

// TestTimeInSumsStaysAndTheOpenOne: 07#10's time in status is every stay in it, the open one up
// to now; a move whose from is not the last status ends no stay.
func TestTimeInSumsStaysAndTheOpenOne(t *testing.T) {
	t.Parallel()
	b := e62Tasks()[1]
	if got := flow.TimeIn(b, domain.StatusReady, at("2026-12-04 12:00")); got != 61*time.Hour {
		t.Errorf("B in ready: %s, want 61h (45h + 16h)", got)
	}
	e := e62Tasks()[4]
	if got := flow.TimeIn(e, domain.StatusInProgress, at("2026-12-01 15:10")); got != time.Hour {
		t.Errorf("E in progress, open: %s, want 1h", got)
	}
	if got := flow.TimeIn(flow.Task{}, domain.StatusReady, at("2026-12-01 15:10")); got != 0 {
		t.Errorf("no moves: %s", got)
	}
	odd := e
	odd.Moves = append([]flow.Move(nil), e.Moves...)
	odd.Moves[1].From = domain.StatusInbox
	if got := len(flow.Stays(odd)); got != 1 {
		t.Errorf("stays across a broken chain: %d, want 1", got)
	}
}

// TestPeriodEdges: a move at a day's first instant belongs to that day; the period's end is
// outside it; a start after the done entry gives no cycle time; with no value a number is "too
// few" even when flow.min_samples is 0.
func TestPeriodEdges(t *testing.T) {
	t.Parallel()
	first := task("X", "2026-12-01 00:00 ready", "2026-12-01 00:00 claimed", "2026-12-01 00:00 in_progress",
		"2026-12-01 00:00 done")
	late := task("Y", "2026-11-30 10:00 ready", "2026-12-02 00:00 done")
	late.FirstStartedAt = new(at("2026-12-03 00:00"))
	p := flow.Period{First: at("2026-12-01 13:00"), Days: 1, Location: toronto}
	s := flow.Summarize([]flow.Task{first, late}, p, at("2026-12-01 12:00"), 1)
	if len(s.Done) != 1 || s.Done[0] != "X" || len(s.Days[0].Done) != 1 {
		t.Errorf("done: %v, day: %+v", s.Done, s.Days[0])
	}
	if s.Cycle.N != 1 || s.Cycle.Median != 0 || s.Wait.N != 1 || s.Lead.TooFew {
		t.Errorf("cycle %+v wait %+v lead %+v", s.Cycle, s.Wait, s.Lead)
	}
	if len(s.Days[0].WIP) != 0 || s.ActiveWIP != 0 {
		t.Errorf("WIP: %+v %d", s.Days[0], s.ActiveWIP)
	}
	s = flow.Summarize([]flow.Task{late}, flow.Period{First: at("2026-12-02 00:00"), Days: 1, Location: toronto},
		at("2026-12-04 00:00"), 0)
	if len(s.ClosedWithoutAttempt) != 1 || !s.Cycle.TooFew || s.Cycle.N != 0 || !s.Wait.TooFew {
		t.Errorf("late start: %+v", s)
	}
}

// TestNearestRank: the median and 85th percentile of 1..20 minutes are the 10th and 17th values.
func TestNearestRank(t *testing.T) {
	t.Parallel()
	var tasks []flow.Task
	for i := range 20 {
		created := at("2026-12-01 08:00")
		tasks = append(tasks, flow.Task{
			Key: string(rune('a' + i)), Status: domain.StatusDone, CreatedAt: created,
			Moves: []flow.Move{
				{At: created, To: domain.StatusInbox},
				{At: created.Add(time.Duration(i+1) * time.Minute), From: domain.StatusInbox, To: domain.StatusDone},
			},
		})
	}
	s := flow.Summarize(tasks, flow.Period{First: at("2026-12-01 00:00"), Days: 1, Location: toronto},
		at("2026-12-02 00:00"), 5)
	if s.Lead.Median != 10*time.Minute || s.Lead.P85 != 17*time.Minute || s.Lead.N != 20 {
		t.Errorf("lead: %+v", s.Lead)
	}
}
