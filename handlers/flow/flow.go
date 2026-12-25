// Package flow is the Flow page at /flow (07#3.5, O-20, W6-08): the flow numbers of a period under
// the List's filters, each with the keys of the tasks it counted, and the previous period's for a trend.
package flow

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	flowmath "github.com/zbmowrey/ergon/internal/core/domain/flow"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// tagMenu is how many tags the filter menu offers (one page of tag.list).
const tagMenu = 200

// DefaultDays is the period when none is asked for (07#3.5).
const DefaultDays = 7

const dateLayout = "2006-01-02"

// Stat is one number's median and 85th percentile, in seconds, over N values from the tasks Keys;
// TooFew (under flow.min_samples) gives no values (O-20 criterion 4).
type Stat struct {
	N      int      `json:"n"`
	TooFew bool     `json:"too_few"`
	Median float64  `json:"median_seconds"`
	P85    float64  `json:"p85_seconds"`
	Keys   []string `json:"keys"`
}

// Measure is a stat with the previous period's, for the trend.
type Measure struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Stat     Stat   `json:"stat"`
	Previous Stat   `json:"previous"`
}

// Count is a number of tasks with their keys, under a label.
type Count struct {
	ID   string   `json:"id"`
	N    int      `json:"n"`
	Keys []string `json:"keys"`
}

// Day is one day of the period.
type Day struct {
	Date string `json:"date"`
	Done Count  `json:"done"`
	WIP  Count  `json:"wip"`
}

// Period says which days the numbers cover.
type Period struct {
	First string `json:"first"`
	Last  string `json:"last"`
	Days  int    `json:"days"`
}

// Page is the view: its numbers, or the sentence shown instead when the address could not be read.
type Page struct {
	Period       Period    `json:"period"`
	Done         Count     `json:"done"`
	PreviousDone int       `json:"previous_done"`
	Days         []Day     `json:"days"`
	Measures     []Measure `json:"measures"`
	WIPNow       []Count   `json:"wip_now"`
	ActiveWIP    int       `json:"active_wip"`
	InStatus     []Measure `json:"in_status"`
	Flags        []Count   `json:"flags"`
	Problem      string    `json:"problem"`
}

// Show renders the page inside the frame. The numbers are read when the page opens and again when
// the page asks (at most once a minute, 07#3.5); they do not follow every signal.
func Show(r *web.Request) *web.Response {
	if to := frame.OpenTask(r); to != nil {
		return to
	}
	core, caller := services.From(r).Core, frame.Caller(r)
	query := r.URL.Query()
	props := inertia.Props{
		"flow": inertia.Lazy(func(ctx context.Context) (Page, error) { return read(ctx, core, caller, query) }),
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
	return inertia.Render("Flow", frame.With(r, props))
}

// request is the address read: the period and the List's filters.
type request struct {
	days int
	from *time.Time
	list ops.TaskList
}

// parse reads days (7, 30 or 90), or from and to (a range of at most 366 days), and the List's
// filters from the rest.
func parse(query url.Values) (request, error) {
	rest := url.Values{}
	for name, v := range query {
		if name != "days" && name != "from" && name != "to" {
			rest[name] = v
		}
	}
	// Closed tasks have no holder, nor flags, and seldom wait: the period's numbers would mislead.
	if err := services.RefuseFilters(rest, "flag", "holder", "waiting_on_owner"); err != nil {
		return request{}, err
	}
	list, err := services.TaskListQuery(rest)
	if err != nil {
		return request{}, err
	}
	req := request{days: DefaultDays, list: list}
	if f, t := query.Get("from"), query.Get("to"); f != "" || t != "" {
		return rangeOf(req, f, t)
	}
	if d := query.Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || (n != 7 && n != 30 && n != 90) {
			return request{}, fmt.Errorf("days is 7, 30 or 90, not %q", d)
		}
		req.days = n
	}
	return req, nil
}

func rangeOf(req request, from, to string) (request, error) {
	a, errA := time.Parse(dateLayout, from)
	b, errB := time.Parse(dateLayout, to)
	if errA != nil || errB != nil {
		return request{}, fmt.Errorf("a range needs from and to as dates (YYYY-MM-DD)")
	}
	days := int(b.Sub(a).Hours()/24) + 1
	if days < 1 || days > ops.FlowPeriodMax {
		return request{}, fmt.Errorf("a range is 1 to %d days", ops.FlowPeriodMax)
	}
	// Noon UTC falls on the same date in every instance time zone the core reads it in.
	noon := a.Add(12 * time.Hour)
	req.days, req.from = days, &noon
	return req, nil
}

func read(ctx context.Context, core *ops.Core, caller domain.Caller, query url.Values) (Page, error) {
	problem := func(s string) Page {
		return Page{Days: []Day{}, Measures: []Measure{}, WIPNow: []Count{}, InStatus: []Measure{}, Flags: []Count{}, Problem: s}
	}
	req, err := parse(query)
	if err != nil {
		return problem(strings.TrimSuffix(err.Error(), ".") + "."), nil
	}
	page, err := build(ctx, core, caller, req)
	if sentence, ok := services.Problem(err); ok {
		return problem(sentence), nil
	}
	return page, err
}

func build(ctx context.Context, core *ops.Core, caller domain.Caller, req request) (Page, error) {
	q := ops.FlowQuery{Filter: req.list.Query.Filter, Attention: 1, Days: req.days, From: req.from}
	cur, err := core.SummarizeFlow(ctx, caller, q)
	if err != nil {
		return Page{}, err
	}
	q.From = new(cur.PeriodFirst.AddDate(0, 0, -req.days))
	prev, err := core.SummarizeFlow(ctx, caller, q)
	if err != nil {
		return Page{}, err
	}
	flags, err := flagKeys(ctx, core, caller, req.list)
	return assemble(cur, prev, flags, req.days), err
}

// flagKeys are the keys of the open tasks under each flag code, over the List's filters.
func flagKeys(ctx context.Context, core *ops.Core, caller domain.Caller, list ops.TaskList) (map[domain.FlagCode][]string, error) {
	out := map[domain.FlagCode][]string{}
	list.Limit, list.After = ops.PageMax, nil
	for {
		page, err := core.ListTasks(ctx, caller, list)
		for i, t := range page.Tasks {
			for _, f := range services.FlagsAt(page.Flags, i).Flags {
				out[f.Code] = append(out[f.Code], t.Key)
			}
		}
		if err != nil || !page.More || len(page.Tasks) == 0 {
			return out, err
		}
		list.After = new(page.Sort.PositionOf(page.Tasks[len(page.Tasks)-1]))
	}
}

// assemble puts the two periods' numbers in the page's shape.
func assemble(cur, prev ops.FlowSummary, flags map[domain.FlagCode][]string, days int) Page {
	c, p := cur.Period, prev.Period
	out := Page{
		Period: Period{First: cur.PeriodFirst.Format(dateLayout), Last: cur.PeriodFirst.AddDate(0, 0, days-1).Format(dateLayout), Days: days},
		Done:   count("done", c.Done), PreviousDone: len(p.Done), ActiveWIP: c.ActiveWIP,
		Days: []Day{}, WIPNow: []Count{}, InStatus: []Measure{}, Flags: []Count{},
	}
	for _, d := range c.Days {
		out.Days = append(out.Days, Day{Date: d.Start.Format(dateLayout), Done: count("done", d.Done), WIP: count("wip", d.WIP)})
	}
	out.Measures = []Measure{
		{"lead", "Lead time", stat(c.Lead), stat(p.Lead)},
		{"cycle", "Cycle time", stat(c.Cycle), stat(p.Cycle)},
		{"wait", "Wait before work", stat(c.Wait), stat(p.Wait)},
	}
	for _, s := range statusOrder() {
		if keys := c.WIPKeys[s]; len(keys) > 0 {
			out.WIPNow = append(out.WIPNow, count(string(s), keys))
		}
		if _, ok := c.TimeInStatus[s]; ok {
			out.InStatus = append(out.InStatus, Measure{string(s), string(s), stat(c.TimeInStatus[s]), stat(p.TimeInStatus[s])})
		}
	}
	for _, code := range flagOrder() {
		if keys := flags[code]; len(keys) > 0 {
			out.Flags = append(out.Flags, count(string(code), keys))
		}
	}
	return out
}

// flagOrder is the flag codes in the order 07#7 lists them.
func flagOrder() []domain.FlagCode {
	return []domain.FlagCode{
		domain.FlagLeaseExpired, domain.FlagHeartbeatLate, domain.FlagAttemptsExhausted, domain.FlagDependencyDropped,
		domain.FlagStaleCalls, domain.FlagAging, domain.FlagNotStarted, domain.FlagOverExpected, domain.FlagRetried,
		domain.FlagOverdue,
	}
}

// statusOrder is the open statuses in the order the frame shows them (02#5).
func statusOrder() []domain.Status {
	return []domain.Status{
		domain.StatusInbox, domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress,
		domain.StatusNeedsOwner, domain.StatusBlocked, domain.StatusInReview,
	}
}

func count(id string, keys []string) Count {
	if keys == nil {
		keys = []string{}
	}
	return Count{ID: id, N: len(keys), Keys: keys}
}

func stat(s flowmath.Stat) Stat {
	keys := s.Keys
	if keys == nil {
		keys = []string{}
	}
	return Stat{N: s.N, TooFew: s.TooFew, Median: s.Median.Seconds(), P85: s.P85.Seconds(), Keys: keys}
}
