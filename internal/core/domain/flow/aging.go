package flow

import (
	"slices"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// MinSlow is the floor of an adaptive slow threshold (AG-2).
const MinSlow = 10 * time.Minute

// StaySample is what AG-1 reads of one status's completed stays in the window: how many, and their
// nearest-rank median.
type StaySample struct {
	N      int
	Median time.Duration
}

// StaySamples are AG-1's samples: for each status, the completed stays of leaf tasks (DV-10) that
// ended in [since, now).
func StaySamples(tasks []Task, since, now time.Time) map[domain.Status]StaySample {
	by := map[domain.Status][]time.Duration{}
	for _, t := range tasks {
		if t.Parent {
			continue
		}
		for _, st := range Stays(t) {
			if within(st.To, since, now) {
				by[st.Status] = append(by[st.Status], st.To.Sub(st.From))
			}
		}
	}
	out := make(map[domain.Status]StaySample, len(by))
	for s, v := range by {
		slices.Sort(v)
		out[s] = StaySample{N: len(v), Median: rank(v, 50)}
	}
	return out
}

// AdaptiveSlow is AG-2 for one status: with at least minSamples stays, factor times their median,
// never above the stuck threshold (when it is on) and never below MinSlow; with fewer, the fixed
// threshold marked as the default. A status with ageing off (slow 0) stays off.
func AdaptiveSlow(fixed domain.Aging, sample StaySample, factor float64, minSamples int) domain.Aging {
	if fixed.Slow == 0 {
		return fixed
	}
	if sample.N < max(minSamples, 1) {
		fixed.DefaultSlow = true
		return fixed
	}
	slow := max(time.Duration(factor*float64(sample.Median)), MinSlow)
	if fixed.Stuck > 0 {
		slow = min(slow, fixed.Stuck)
	}
	return domain.Aging{Slow: slow.Round(time.Second), Stuck: fixed.Stuck}
}
