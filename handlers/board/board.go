// Package board is the Board view at /board (07#3.2, W5-03): a column per status with the
// server's count, done and dropped limited to the last days by closed_at, and cards that the page
// groups into swimlanes by lane. Cards move by drag, keys or menu (moves.go, W5-13).
package board

import (
	"context"
	"net/url"
	"slices"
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

// Column is one status: the cards drawn and whether more matched than were drawn. Count is the
// number of matching cards when the Board is filtered (O-07 criterion 5), so the header reflects the
// filter; with More set it is a floor ("100+"). Unfiltered, the frame's counts head the columns.
type Column struct {
	Status string           `json:"status"`
	Items  []map[string]any `json:"items"`
	More   bool             `json:"more"`
	Count  *int             `json:"count,omitempty"`
}

// Page is every column in the order of the statuses, or the sentence shown instead.
type Page struct {
	Columns  []Column `json:"columns"`
	Problem  string   `json:"problem"`
	Days     int      `json:"closed_window_days"`
	Filtered bool     `json:"filtered"`
}

// filterNames are the List's filters the Board honours (O-07 criterion 5); status picks the columns.
func filterNames() []string {
	return []string{"status", "priority", "lane", "project", "tag", "type"}
}

// filtersOf keeps the address's filters the Board honours, and whether there is any.
func filtersOf(query url.Values) (url.Values, bool) {
	out := url.Values{}
	for _, n := range filterNames() {
		if v := query.Get(n); v != "" {
			out.Set(n, v)
		}
	}
	return out, len(out) > 0
}

// Show renders the Board inside the frame.
func Show(r *web.Request) *web.Response {
	if to := frame.OpenTask(r); to != nil {
		return to
	}
	core, caller := services.From(r).Core, frame.Caller(r)
	query := r.URL.Query()
	props := inertia.Props{
		"board": inertia.Lazy(func(ctx context.Context) (Page, error) {
			return read(ctx, core, caller, time.Now(), query)
		}),
		"tags": inertia.Lazy(func(ctx context.Context) ([]string, error) {
			page, err := core.ListTags(ctx, caller, ops.TagPageQuery{Limit: tagMenu})
			names := make([]string, 0, len(page.Tags))
			for _, t := range page.Tags {
				names = append(names, t.Tag.Name)
			}
			return names, err
		}),
		"targets": Targets(),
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

// tagMenu is how many tags the filter menu offers (one page of tag.list), as on the List.
const tagMenu = 200

// read asks task.list once per status, with the address's filters; done and dropped ask only for
// tasks closed in the window. A status filter leaves the other columns empty; a filter it cannot
// read becomes the page's problem.
func read(ctx context.Context, core *ops.Core, caller domain.Caller, now time.Time, query url.Values) (Page, error) {
	filters, filtered := filtersOf(query)
	list, err := services.TaskListQuery(filters)
	if err != nil {
		problem, ok := services.Problem(err)
		if !ok {
			return Page{}, err
		}
		return Page{Columns: []Column{}, Problem: problem, Days: closedWindowDays}, nil
	}
	wanted := list.Query.Filter.Statuses
	out := Page{Columns: []Column{}, Days: closedWindowDays, Filtered: filtered}
	rd := reader{core: core, caller: caller, holds: services.ReadHolds(ctx, core, caller), since: now.AddDate(0, 0, -closedWindowDays)}
	for _, s := range order() {
		if len(wanted) > 0 && !slices.Contains(wanted, s) {
			zero := 0
			out.Columns = append(out.Columns, Column{Status: string(s), Items: []map[string]any{}, Count: &zero})
			continue
		}
		col, err := rd.column(ctx, list.Query.Filter, s)
		if err != nil {
			return Page{}, err
		}
		if filtered {
			n := len(col.Items)
			col.Count = &n
		}
		out.Columns = append(out.Columns, col)
	}
	return out, nil
}

// reader is what reading a column needs besides the filter: the core, the caller, the holds for
// the cards and the start of the closed window.
type reader struct {
	core   *ops.Core
	caller domain.Caller
	holds  services.Holds
	since  time.Time
}

// column reads one status's cards under the filter; done and dropped only those closed since.
func (rd reader) column(ctx context.Context, f domain.TaskFilter, s domain.Status) (Column, error) {
	core, caller, holds, since := rd.core, rd.caller, rd.holds, rd.since
	f.Statuses, f.IncludeClosed = []domain.Status{s}, true
	if s == domain.StatusDone || s == domain.StatusDropped {
		f.ClosedAfter = &since
	}
	page, err := core.ListTasks(ctx, caller, ops.TaskList{Query: domain.TaskQuery{Filter: f}, Limit: columnLimit})
	if err != nil {
		return Column{}, err
	}
	col := Column{Status: string(s), Items: []map[string]any{}, More: page.More}
	for i, t := range page.Tasks {
		col.Items = append(col.Items, holds.Row(t, services.FlagsAt(page.Flags, i)))
	}
	return col, nil
}
