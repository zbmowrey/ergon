package today

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Runs is what an outside scheduler reported of its runs (02#22): the open ones, null on a past day,
// and those that ended in the window. They are not tasks and are in no other list or count (RU-1).
type Runs struct {
	Open  *Section `json:"open"`
	Ended Section  `json:"ended"`
	// EndedStates counts every run that ended in the window by its end, the ones not listed too.
	EndedStates map[domain.RunState]int `json:"ended_states"`
	// LastReportAt is when any scheduler last reported, by Ergon's clock; null when none ever did.
	LastReportAt *time.Time `json:"last_report_at"`
}

// runsUnread stands in a list of runs whose read failed.
const runsUnread = "The scheduled jobs could not be loaded."

func (rd reader) runs(ctx context.Context, w Window) (Runs, error) {
	out := Runs{EndedStates: map[domain.RunState]int{}}
	var oerr error
	if w.IsToday { // read first: a run that ends in between shows twice until the next read, never not at all
		read, err := rd.openRuns(ctx)
		open, err := runsSection(ctx, read, err)
		out.Open, oerr = &open, err
	}
	read, err := rd.endedRuns(ctx, w, &out)
	out.Ended, err = runsSection(ctx, read, err)
	return out, errors.Join(oerr, err)
}

// runsSection is SectionOf for a list of runs. They stand beside the tasks, so a read that failed is
// logged and costs its own list, not the page; it fails the page only when the request itself is over.
func runsSection(ctx context.Context, s Section, err error) (Section, error) {
	out, err := SectionOf(s, err)
	if err == nil || ctx.Err() != nil {
		return out, err
	}
	slog.ErrorContext(ctx, "today: the scheduled runs could not be read", "error", err)
	out.Problem = runsUnread
	return out, nil
}

func (rd reader) openRuns(ctx context.Context) (Section, error) {
	page, err := rd.core.ListRuns(ctx, rd.caller, ops.RunList{
		States: []domain.RunState{domain.RunRunning, domain.RunWaiting}, Limit: ops.PageMax,
	})
	out := Section{Total: len(page.Runs), More: page.More}
	for _, r := range page.Runs {
		out.Items = append(out.Items, runRow(r))
	}
	return out, err
}

// endedRuns lists the runs that ended inside the window, the latest end first. run.list pages by
// the start, so every page is read before the order is known.
func (rd reader) endedRuns(ctx context.Context, w Window, into *Runs) (Section, error) {
	in := ops.RunList{EndedFrom: &w.From, EndedBefore: &w.To, Limit: ops.PageMax}
	var runs []domain.ScheduledRun
	for more := true; more; {
		page, err := rd.core.ListRuns(ctx, rd.caller, in)
		if err != nil {
			return Section{}, err
		}
		runs, into.LastReportAt = append(runs, page.Runs...), page.LastReport
		if more = page.More; more {
			in.Cursor = page.Runs[len(page.Runs)-1].ID.String()
		}
	}
	slices.SortStableFunc(runs, func(a, b domain.ScheduledRun) int { return b.EndedAt.Compare(*a.EndedAt) })
	var out Section
	for _, r := range runs {
		into.EndedStates[r.State]++
		out.add(runRow(r))
	}
	return out, nil
}

func runRow(r domain.ScheduledRun) map[string]any {
	return map[string]any{
		"id": r.ID, "job": r.Job, "title": r.Title, "model": r.Model, "state": r.State, "outcome": Short(r.Outcome),
		"started_at": r.StartedAt, "ended_at": r.EndedAt, "last_reported_at": r.LastReportedAt,
	}
}
