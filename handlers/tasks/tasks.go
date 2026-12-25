// Package tasks is the List view at /tasks (07#3.1, W5-01): a page of tasks by task.list's
// filters and sort, or task.search's hits when the address holds q, with a load more.
package tasks

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/handlers/views"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Page is one page of the List: its rows, the cursor of the next page ("" on the last), and the
// sentence shown instead of rows when the address could not be read.
type Page struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor"`
	Problem    string           `json:"problem"`
}

// tagMenu is how many tags the filter menu offers (one page of tag.list).
const tagMenu = 200

// Index renders the List inside the frame. Load more asks for the page prop alone with the next
// cursor, and the client appends its items.
func Index(r *web.Request) *web.Response {
	if to := frame.OpenTask(r); to != nil {
		return to
	}
	core, caller := services.From(r).Core, frame.Caller(r)
	query := r.URL.Query()
	props := inertia.Props{
		"page": inertia.Lazy(func(ctx context.Context) (Page, error) {
			return read(ctx, core, caller, query)
		}).AppendAt("items"),
		"lanes": inertia.Lazy(func(ctx context.Context) ([]string, error) {
			lanes, err := core.ListLanes(ctx, caller, false)
			keys := make([]string, 0, len(lanes))
			for _, l := range lanes {
				keys = append(keys, l.Key)
			}
			return keys, err
		}),
		"tags": inertia.Lazy(func(ctx context.Context) ([]string, error) {
			page, err := core.ListTags(ctx, caller, ops.TagPageQuery{Limit: tagMenu})
			names := make([]string, 0, len(page.Tags))
			for _, t := range page.Tags {
				names = append(names, t.Tag.Name)
			}
			return names, err
		}),
	}
	return inertia.Render("Tasks", frame.With(r, props))
}

// read answers the address: a search when q is set (no sort and no later page), else a page of
// task.list. A refusal or an argument it cannot read becomes the page's problem.
func read(ctx context.Context, core *ops.Core, caller domain.Caller, query url.Values) (Page, error) {
	if keys := strings.TrimSpace(query.Get(KeysParam)); keys != "" {
		return readKeys(ctx, core, caller, keys)
	}
	phrase := strings.TrimSpace(query.Get("q"))
	rest := url.Values{}
	for name, v := range query {
		if name != "q" && name != views.ViewParam && (phrase == "" || name != "sort") {
			rest[name] = v
		}
	}
	list, err := services.TaskListQuery(rest)
	if err == nil && phrase != "" {
		err = services.RefuseFilters(rest, "flag") // a search does not take it
	}
	var out Page
	holds := services.ReadHolds(ctx, core, caller)
	switch {
	case err != nil:
	case phrase != "":
		var hits []domain.SearchHit
		hits, err = core.SearchTasks(ctx, caller, ops.TaskSearch{
			Phrase: phrase, Filter: list.Query.Filter, Parent: list.Parent, CreatedBy: list.CreatedBy, Limit: ops.SearchMax,
		})
		for _, h := range hits {
			out.Items = append(out.Items, holds.Row(h.Task, h.Flags))
		}
	default:
		var page ops.TaskPage
		page, err = core.ListTasks(ctx, caller, list)
		for i, t := range page.Tasks {
			out.Items = append(out.Items, holds.Row(t, services.FlagsAt(page.Flags, i)))
		}
		out.NextCursor = page.NextCursor()
	}
	if err != nil {
		return failed(err)
	}
	if out.Items == nil {
		out.Items = []map[string]any{}
	}
	return out, nil
}
