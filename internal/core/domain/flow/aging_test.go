package flow_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
)

// AG-2's bounds (W6-04): factor times the median, at most stuck, at least 10 minutes, the fixed
// default under min_samples, off stays off.
func TestAdaptiveSlowKeepsAG2sBounds(t *testing.T) {
	fixed := domain.Aging{Slow: 2 * time.Hour, Stuck: 8 * time.Hour}
	for name, c := range map[string]struct {
		fixed  domain.Aging
		sample flow.StaySample
		want   domain.Aging
	}{
		"twice the median":      {fixed, flow.StaySample{N: 20, Median: 90 * time.Minute}, domain.Aging{Slow: 3 * time.Hour, Stuck: 8 * time.Hour}},
		"capped at stuck":       {fixed, flow.StaySample{N: 25, Median: 6 * time.Hour}, domain.Aging{Slow: 8 * time.Hour, Stuck: 8 * time.Hour}},
		"at least 10 minutes":   {fixed, flow.StaySample{N: 40, Median: time.Minute}, domain.Aging{Slow: 10 * time.Minute, Stuck: 8 * time.Hour}},
		"too few: the default":  {fixed, flow.StaySample{N: 19, Median: time.Hour}, domain.Aging{Slow: 2 * time.Hour, Stuck: 8 * time.Hour, DefaultSlow: true}},
		"none: the default":     {fixed, flow.StaySample{}, domain.Aging{Slow: 2 * time.Hour, Stuck: 8 * time.Hour, DefaultSlow: true}},
		"slow off stays off":    {domain.Aging{Stuck: 8 * time.Hour}, flow.StaySample{N: 30, Median: time.Hour}, domain.Aging{Stuck: 8 * time.Hour}},
		"stuck off: no ceiling": {domain.Aging{Slow: time.Hour}, flow.StaySample{N: 30, Median: 10 * time.Hour}, domain.Aging{Slow: 20 * time.Hour}},
	} {
		if got := flow.AdaptiveSlow(c.fixed, c.sample, 2, 20); got != c.want {
			t.Errorf("%s: %+v; want %+v", name, got, c.want)
		}
	}
}

// AG-1: completed stays that ended in the window, leaf tasks only; an open stay is no sample.
func TestStaySamplesCountCompletedStaysInTheWindow(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	h := func(n int) time.Time { return t0.Add(time.Duration(n) * time.Hour) }
	mv := func(at time.Time, from, to domain.Status) flow.Move { return flow.Move{At: at, From: from, To: to} }
	worked := func(key string, start, end int) flow.Task {
		return flow.Task{Key: key, Moves: []flow.Move{
			mv(h(start), domain.StatusClaimed, domain.StatusInProgress), mv(h(end), domain.StatusInProgress, domain.StatusInReview),
		}}
	}
	parent := worked("P", 10, 30)
	parent.Parent = true
	tasks := []flow.Task{
		worked("A", 10, 11), worked("B", 10, 13), worked("C", 10, 15), // ended in the window: 1, 3, 5 h
		worked("D", 0, 2), // ended before it
		parent,
		{Key: "E", Moves: []flow.Move{mv(h(10), domain.StatusClaimed, domain.StatusInProgress)}}, // still open
	}
	got := flow.StaySamples(tasks, h(5), h(40))
	if s := got[domain.StatusInProgress]; s.N != 3 || s.Median != 3*time.Hour {
		t.Errorf("in_progress: %+v; want 3 stays, median 3 h", s)
	}
	if _, ok := got[domain.StatusInReview]; ok {
		t.Errorf("in_review has no completed stay: %+v", got)
	}
}
