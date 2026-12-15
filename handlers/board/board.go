// Package board is the Board view at /board (07#3.2, W5-03): a column per status with the
// server's count, done and dropped limited to the last days by closed_at, and cards that the page
// groups into swimlanes by lane. No drag yet.
package board

import (
	"context"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// closedWindowDays is how far back done and dropped show (dashboard.closed_window_days, 07#3.2).
const closedWindowDays = 7

// order is the columns left to right (02#5).
func order() []domain.Status {
	return []domain.Status{
		domain.StatusInbox, domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress, domain.StatusNeedsOwner,
		domain.StatusBlocked, domain.StatusInReview, domain.StatusDone, domain.StatusDropped,
	}
}

// columnLimit is how many cards one column draws; its header count stays the server's.
const columnLimit = 100

// Column is one status: the cards drawn and whether more matched than were drawn.
type Column struct {
	Status string           `json:"status"`
	Items  []map[string]any `json:"items"`
	More   bool             `json:"more"`
}

// Page is every column in the order of the statuses, or the sentence shown instead.
type Page struct {
	Columns []Column `json:"columns"`
	Problem string   `json:"problem"`
	Days    int      `json:"closed_window_days"`
}

// Show renders the Board inside the frame.
func Show(r *web.Request) *web.Response {
	core, caller := services.From(r).Core, frame.Caller(r)
	props := inertia.Props{
		"board": inertia.Lazy(func(ctx context.Context) (Page, error) { return read(ctx, core, caller, time.Now()) }),
		"lanes": inertia.Lazy(func(ctx context.Context) ([]string, error) {
			lanes, err := core.ListLanes(ctx, caller, false)
			keys := make([]string, 0, len(lanes))
			for _, l := range lanes {
				keys = append(keys, l.Key)
			}
			return keys, err
		}),
	}
	return inertia.Render("Board", frame.With(r, props))
}

// read asks task.list once per status; done and dropped ask only for tasks closed in the window.
func read(ctx context.Context, core *ops.Core, caller domain.Caller, now time.Time) (Page, error) {
	out := Page{Columns: []Column{}, Days: closedWindowDays}
	since := now.AddDate(0, 0, -closedWindowDays)
	for _, s := range order() {
		f := domain.TaskFilter{Statuses: []domain.Status{s}}
		if s == domain.StatusDone || s == domain.StatusDropped {
			f.ClosedAfter = &since
		}
		page, err := core.ListTasks(ctx, caller, ops.TaskList{Query: domain.TaskQuery{Filter: f}, Limit: columnLimit})
		if err != nil {
			problem, ok := services.Problem(err)
			if !ok {
				return Page{}, err
			}
			return Page{Columns: []Column{}, Problem: problem, Days: closedWindowDays}, nil
		}
		col := Column{Status: string(s), Items: []map[string]any{}, More: page.More}
		for _, t := range page.Tasks {
			col.Items = append(col.Items, services.TaskRow(t))
		}
		out.Columns = append(out.Columns, col)
	}
	return out, nil
}
