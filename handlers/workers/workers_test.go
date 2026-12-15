package workers

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

func ended(at time.Time, label *string, claimed time.Time) ops.AttemptView {
	return ops.AttemptView{Attempt: domain.Attempt{EndedAt: &at, WorkerLabel: label, ClaimedAt: claimed}}
}

func TestGroupPlacesAWorkerByItsLeases(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	recent := []ops.AttemptView{ended(now.Add(-2*time.Hour), nil, now)}
	old := []ops.AttemptView{ended(now.Add(-30*time.Hour), nil, now)}
	for _, c := range []struct {
		name       string
		open, live bool
		ended      []ops.AttemptView
		want       string
	}{
		{"live lease", true, true, nil, groupWorking},
		{"late or expired is not working", true, false, recent, groupStalled},
		{"ended within the window", false, false, recent, groupIdle},
		{"ended long ago", false, false, old, groupNotSeen},
		{"never worked", false, false, nil, groupNotSeen},
	} {
		if got := group(c.open, c.live, c.ended, now); got != c.want {
			t.Errorf("%s: want %s, got %s", c.name, c.want, got)
		}
	}
}

func TestLabelIsTheLatestAttemptsWorkerLabel(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	older, newer := "alpha tab 1", "alpha tab 2"
	got := label(
		[]ops.AttemptView{ended(now, &newer, now)},
		[]ops.AttemptView{ended(now, &older, now.Add(-time.Hour)), ended(now, nil, now.Add(time.Hour))},
	)
	if got != newer {
		t.Errorf("want %q, got %v", newer, got)
	}
	if label(nil, nil) != nil {
		t.Errorf("a worker with no attempts has no label")
	}
}
