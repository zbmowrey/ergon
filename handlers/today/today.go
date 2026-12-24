package today

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

const (
	// ListRows is how many finished, and how many waiting, tasks the page lists; the totals count them all.
	ListRows = 50
	// summaryMax is how much of a result's summary a row holds, in characters.
	summaryMax = 280
)

// Day says which day the page covers and how to reach the ones beside it.
type Day struct {
	Date     string `json:"date"`
	Zone     string `json:"zone"`
	IsToday  bool   `json:"is_today"`
	Previous string `json:"previous"`
	Next     string `json:"next"`
}

// Section is one list: its rows, how many there are (More: at least that many), or the sentence
// shown instead when the read was refused, so a list that could not be read never shows as empty.
type Section struct {
	Items   []map[string]any `json:"items"`
	Total   int              `json:"total"`
	More    bool             `json:"more"`
	Problem string           `json:"problem"`
}

// Page is the view at AsOf. Active, Waiting, Asked and Next say how things stand now, so a past day has
// none of them (null), only what it finished.
type Page struct {
	Day     Day       `json:"day"`
	AsOf    time.Time `json:"as_of"`
	Done    Section   `json:"done"`
	Dropped int       `json:"dropped"`
	Active  *Section  `json:"active"`
	Waiting *Section  `json:"waiting"`
	Asked   *Section  `json:"asked"`
	Next    *Section  `json:"next"`
	Runs    Runs      `json:"runs"`
	Problem string    `json:"problem"`
}

// Show renders the page inside the frame.
func Show(r *web.Request) *web.Response {
	if to := frame.OpenTask(r); to != nil {
		return to
	}
	rd, query := reader{services.From(r).Core, frame.Caller(r)}, r.URL.Query()
	props := inertia.Props{
		"today": inertia.Lazy(func(ctx context.Context) (Page, error) { return rd.page(ctx, query, time.Now()) }).
			LiveOn(realtime.Instance, realtime.Signal{}),
	}
	return inertia.Render("Today", frame.With(r, props))
}

type reader struct {
	core   *ops.Core
	caller domain.Caller
}

func (rd reader) page(ctx context.Context, query url.Values, now time.Time) (Page, error) {
	out := Page{AsOf: now, Done: Section{Items: []map[string]any{}}}
	meta, err := rd.core.DescribeMeta(ctx, rd.caller)
	if err != nil {
		problem, ok := services.Problem(err)
		out.Problem = problem
		return out, unless(ok, err)
	}
	w, problem := WindowOf(query, instanceZone(meta.Settings), now)
	if problem != "" {
		out.Problem = problem
		return out, nil
	}
	out.Day = w.day()
	done, derr := SectionOf(rd.done(ctx, w, &out.Dropped))
	runs, rerr := rd.runs(ctx, w)
	out.Done, out.Runs = done, runs
	if err = errors.Join(derr, rerr); err != nil || !w.IsToday {
		return out, err
	}
	return out, rd.now(ctx, &out)
}

func unless(ok bool, err error) error {
	if ok {
		return nil
	}
	return err
}

// SectionOf turns a refused read into the list's problem; any other error fails the page, but for the
// runs (runsSection).
func SectionOf(s Section, err error) (Section, error) {
	if err != nil {
		problem, ok := services.Problem(err)
		return Section{Items: []map[string]any{}, Problem: problem}, unless(ok, err)
	}
	if s.Items == nil {
		s.Items = []map[string]any{}
	}
	return s, nil
}

// done lists the tasks that are done and closed inside the window, the latest first: a task counts
// once however many attempts it took, one in review or reopened since not at all, and a group not
// beside its children. Closing sets status_changed_at and closed_at together, so that order finds
// the window's end.
func (rd reader) done(ctx context.Context, w Window, dropped *int) (Section, error) {
	in := ops.TaskList{Limit: ops.PageMax, Query: domain.TaskQuery{
		Filter: domain.TaskFilter{
			Statuses: []domain.Status{domain.StatusDone, domain.StatusDropped}, ClosedAfter: new(w.From.Add(-time.Microsecond)),
		},
		Sort: domain.TaskSort{Key: domain.SortStatusChangedAt},
	}}
	var tasks []domain.Task
	err := rd.eachTask(ctx, in, func(t domain.Task) bool {
		switch {
		case !t.StatusChangedAt.Before(w.To):
			return false
		case t.Type == domain.TypeGroup:
		case t.Status == domain.StatusDropped:
			*dropped++
		default:
			tasks = append(tasks, t)
		}
		return true
	})
	out := Section{Total: len(tasks)}
	slices.Reverse(tasks)
	for _, t := range tasks[:min(len(tasks), ListRows)] {
		if err != nil {
			break
		}
		row := taskRow(t)
		row["closed_at"], row["attempts"], row["result"] = t.ClosedAt, t.AttemptCount, nil
		if t.ResultAttemptID != nil {
			var got ops.AttemptGot
			if got, err = rd.core.GetAttempt(ctx, rd.caller, t.ResultAttemptID.String()); err == nil {
				row["result"] = resultRow(got.Attempt)
			}
		}
		out.Items = append(out.Items, row)
	}
	return out, err
}

// eachTask reads task.list page by page until the list ends or keep says stop.
func (rd reader) eachTask(ctx context.Context, in ops.TaskList, keep func(domain.Task) bool) error {
	for {
		page, err := rd.core.ListTasks(ctx, rd.caller, in)
		if err != nil {
			return err
		}
		for _, t := range page.Tasks {
			if !keep(t) {
				return nil
			}
		}
		if !page.More || len(page.Tasks) == 0 {
			return nil
		}
		in.After = new(page.Sort.PositionOf(page.Tasks[len(page.Tasks)-1]))
	}
}

func taskRow(t domain.Task) map[string]any {
	return map[string]any{
		"key": t.Key, "title": t.Title, "status": t.Status, "priority": t.Priority, "project": t.Project, "lane": t.Lane,
	}
}

func resultRow(v ops.AttemptView) map[string]any {
	a := v.Attempt
	return map[string]any{
		"outcome": a.Outcome, "summary": Short(a.Summary), "holder": v.Holder, "worker_label": a.WorkerLabel, "model": a.Model,
	}
}

// Short is the start of a text, cut at summaryMax characters.
func Short(s *string) *string {
	if s == nil {
		return nil
	}
	text := []rune(strings.TrimSpace(*s))
	if len(text) > summaryMax {
		return new(strings.TrimSpace(string(text[:summaryMax])) + "…")
	}
	return new(string(text))
}
