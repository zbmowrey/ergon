package ops

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
)

// flagThresholds are the settings the flags read (07#7.1). In adaptive mode (07#7.4) each slow
// threshold follows the completed stays of the window (AG-1, AG-2), the fixed one standing in, and
// saying so, under flow.aging.min_samples; stuck thresholds never move (AG-3).
func (c *Core) flagThresholds(ctx context.Context) (domain.FlagThresholds, error) {
	set, err := c.storedSettings(ctx)
	if err != nil {
		return domain.FlagThresholds{}, err
	}
	value := func(key string, v any) {
		def, _ := domain.SettingNamed(key)
		_ = json.Unmarshal(settingValue(def, set).Value, v) // a stored setting passed CheckSetting
	}
	num := func(key string) float64 {
		def, _ := domain.SettingNamed(key)
		var v float64
		value(key, &v)
		return def.Capped(v)
	}
	sec := func(key string) time.Duration { return time.Duration(num(key)) * time.Second }
	var mode string
	value("flow.aging.mode", &mode)
	th := domain.FlagThresholds{
		LateAfter: sec("lease.late_after_seconds"), StartAfter: sec("flow.start_after_seconds"),
		OverExpectedFactor: num("flow.over_expected_factor"), RetriedAfter: int64(num("flow.retried_after_attempts")),
		Aging: map[domain.Status]domain.Aging{},
	}
	adaptive := mode != "fixed"
	var samples map[domain.Status]flow.StaySample
	if adaptive {
		if samples, err = c.staySamples(ctx, time.Duration(num("flow.aging.window_days"))*24*time.Hour); err != nil {
			return domain.FlagThresholds{}, err
		}
	}
	open, _ := domain.StatusesOf(domain.GroupOpen)
	for _, s := range open {
		key := "flow.aging." + string(s)
		if !hasSetting(key + ".slow_seconds") {
			continue
		}
		th.Aging[s] = domain.Aging{Slow: sec(key + ".slow_seconds"), Stuck: sec(key + ".stuck_seconds")}
		if adaptive {
			th.Aging[s] = flow.AdaptiveSlow(th.Aging[s], samples[s], num("flow.aging.adaptive_factor"), int(num("flow.aging.min_samples")))
		}
	}
	return th, nil
}

func hasSetting(key string) bool { _, ok := domain.SettingNamed(key); return ok }

// flagsOf is each task's flags at the clock (02#15, P6-a): the attempts and the depends_on links of
// every task in one read each (W6-04), then the tasks those links name and, for a late lease,
// whether its holder is held (C-18).
func (c *Core) flagsOf(ctx context.Context, tasks []domain.Task) ([]domain.FlagSet, error) {
	out := make([]domain.FlagSet, len(tasks))
	if len(tasks) == 0 {
		return out, nil
	}
	th, err := c.flagThresholds(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}
	attempts, err := c.ports.Attempts.ListAttempts(ctx, AttemptQuery{Tasks: ids})
	if err != nil {
		return nil, err
	}
	byTask := map[uuid.UUID][]domain.Attempt{}
	for _, a := range attempts {
		byTask[a.TaskID] = append(byTask[a.TaskID], a)
	}
	links, err := c.ports.Links.DependsOnOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	byFrom := map[uuid.UUID][]domain.Link{}
	for _, l := range links {
		byFrom[l.From] = append(byFrom[l.From], l)
	}
	now := c.now()
	for i, t := range tasks {
		f, err := c.flagFacts(ctx, domain.FlagFacts{Task: t, Attempts: byTask[t.ID]}, byFrom[t.ID], th.LateAfter, now)
		if err != nil {
			return nil, err
		}
		out[i] = domain.Flags(f, th, now)
	}
	return out, nil
}

// flagFacts are what a task's flags read, given the task and its attempts: the attempts by number
// and, while it is open, the tasks its depends_on links name and whether a late lease's holder is
// held (C-18).
func (c *Core) flagFacts(ctx context.Context, f domain.FlagFacts, links []domain.Link, lateAfter time.Duration, now time.Time) (domain.FlagFacts, error) {
	t := f.Task
	slices.SortFunc(f.Attempts, func(a, b domain.Attempt) int { return int(a.Number - b.Number) })
	if t.Status == domain.StatusDone || t.Status == domain.StatusDropped {
		return f, nil
	}
	for _, a := range f.Attempts {
		if a.Open() && a.LeaseStateAt(now, lateAfter) == domain.LeaseLate {
			f.Held = c.holderHeld(ctx, a.Holder)
		}
	}
	var err error
	f.Dependencies, err = c.linkedTasks(ctx, links)
	return f, err
}

// flagOf is one task's flags.
func (c *Core) flagOf(ctx context.Context, t domain.Task) (domain.FlagSet, error) {
	sets, err := c.flagsOf(ctx, []domain.Task{t})
	if err != nil {
		return domain.FlagSet{}, err
	}
	return sets[0], nil
}

// linkedTasks are the tasks the links point at, each with its key.
func (c *Core) linkedTasks(ctx context.Context, links []domain.Link) ([]domain.Task, error) {
	out := make([]domain.Task, 0, len(links))
	for _, l := range links {
		d, err := c.task(ctx, l.To.String())
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}
