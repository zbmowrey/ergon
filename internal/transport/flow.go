package transport

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// FlowArgs is flow.summary's arguments by name, the same on REST (its query) and MCP (05#7): the
// List's filters that say where work stands, the attention rows and the period.
type FlowArgs struct {
	Status   []string `json:"status,omitempty"`
	Lane     []string `json:"lane,omitempty"`
	Project  []string `json:"project,omitempty"`
	Priority []string `json:"priority,omitempty"`
	Limit    int      `json:"limit,omitempty"`
	Days     int      `json:"days,omitempty"`
	From     string   `json:"from,omitempty"`
}

// flow.summary's own argument names.
const (
	argProject  = "project"
	argPriority = "priority"
	argDays     = "days"
	argFrom     = "from"
)

// ParseFlowSummary reads flow.summary's arguments as REST's query holds them: a repeated name or
// values separated by commas mean "any of". A name it does not take is refused.
func ParseFlowSummary(values map[string][]string) (FlowArgs, *ParamError) {
	var a FlowArgs
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if !slices.Contains([]string{fieldStatus, fieldLane, argProject, argPriority, argLimit, argDays, argFrom}, name) {
			return a, &ParamError{Name: name, Code: domain.FieldUnknown, Problem: "is not an argument of flow.summary"}
		}
	}
	words := func(name string) []string {
		var out []string
		for _, v := range values[name] {
			out = append(out, strings.Split(v, ",")...)
		}
		return out
	}
	a.Status, a.Lane, a.Project, a.Priority = words(fieldStatus), words(fieldLane), words(argProject), words(argPriority)
	for name, n := range map[string]*int{argLimit: &a.Limit, argDays: &a.Days} {
		if v := values[name]; len(v) > 0 {
			var err error
			if *n, err = strconv.Atoi(v[0]); err != nil {
				return a, &ParamError{Name: name, Code: domain.FieldWrongType, Problem: mustBeWhole}
			}
		}
	}
	if v := values[argFrom]; len(v) > 0 {
		a.From = v[0]
	}
	return a, nil
}

// FlowQueryOf is the query the arguments ask: each status a status, from a day (2006-01-02).
func FlowQueryOf(a FlowArgs) (ops.FlowQuery, *ParamError) {
	in := ops.FlowQuery{Attention: a.Limit, Days: a.Days}
	status, _ := domain.EnumNamed(fieldStatus)
	for _, s := range a.Status {
		if !status.Has(s) {
			return in, &ParamError{Name: fieldStatus, Code: domain.FieldNotAllowed, Problem: s + " is not a value of status"}
		}
		in.Filter.Statuses = append(in.Filter.Statuses, domain.Status(s))
	}
	for _, p := range a.Priority {
		in.Filter.Priorities = append(in.Filter.Priorities, domain.Priority(p))
	}
	in.Filter.Lanes, in.Filter.Projects = a.Lane, a.Project
	if a.From != "" {
		day, err := time.Parse(time.DateOnly, a.From)
		if err != nil {
			return in, &ParamError{Name: argFrom, Code: domain.FieldMalformed, Problem: "must be a day such as 2026-12-01"}
		}
		in.From = &day
	}
	return in, nil
}

// FlowJSON is flow.summary's answer (07#10): counts, the attention rows as list rows with their
// flags, the thresholds in use and, with a period, its numbers by count (the tasks behind each are
// the dashboard's, W6-08).
func FlowJSON(s ops.FlowSummary) map[string]any {
	rows := make([]map[string]any, 0, len(s.Attention))
	for _, r := range s.Attention {
		t := r.Task
		rows = append(rows, WithFlags(map[string]any{
			"id": t.ID.String(), fieldKey: t.Key, fieldTitle: t.Title, fieldStatus: string(t.Status), fieldLane: orNil(t.Lane), "status_changed_at": t.StatusChangedAt,
		}, r.Flags))
	}
	byLane := map[string]any{}
	for lane, counts := range s.ByLane {
		byLane[lane] = counts
	}
	thresholds := map[string]any{}
	for st, a := range s.Aging {
		thresholds[string(st)] = map[string]any{"slow_seconds": int64(a.Slow.Seconds()), "stuck_seconds": int64(a.Stuck.Seconds()), "default_slow": a.DefaultSlow}
	}
	return map[string]any{
		"by_status": s.ByStatus, "by_lane": byLane, "by_group": s.ByGroup, "by_flag": s.ByFlag,
		"slow": s.Slow, "stuck": s.Stuck, "waiting_on_owner": s.WaitingOnOwner, KeyAttention: rows,
		"thresholds": thresholds, "period": periodJSON(s),
	}
}

func periodJSON(s ops.FlowSummary) any {
	p := s.Period
	if p == nil {
		return nil
	}
	done, wip := make([]int, len(p.Days)), make([]int, len(p.Days))
	for i, d := range p.Days {
		done[i], wip[i] = len(d.Done), len(d.WIP)
	}
	inStatus := map[string]any{}
	for st, x := range p.TimeInStatus {
		inStatus[string(st)] = statJSON(x)
	}
	return map[string]any{
		"first_day": s.PeriodFirst.Format(time.DateOnly), "days": len(p.Days), "done": len(p.Done), "dropped": len(p.Dropped),
		"closed_without_attempt": len(p.ClosedWithoutAttempt), "done_per_day": done, "wip_per_day": wip,
		"lead": statJSON(p.Lead), "cycle": statJSON(p.Cycle), "wait": statJSON(p.Wait), "time_in_status": inStatus,
		"wip_now": p.WIPNow, "active_wip": p.ActiveWIP,
	}
}

// statJSON is one number's median and 85th percentile in seconds, null when too few (O-20 criterion 4).
func statJSON(x flow.Stat) map[string]any {
	out := map[string]any{"n": x.N, "too_few": x.TooFew, "median_seconds": nil, "p85_seconds": nil}
	if !x.TooFew {
		out["median_seconds"], out["p85_seconds"] = int64(x.Median.Seconds()), int64(x.P85.Seconds())
	}
	return out
}
