package feature_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/handlers/workers"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

func endedAt(at time.Time, label *string, claimed time.Time) ops.AttemptView {
	return ops.AttemptView{Attempt: domain.Attempt{EndedAt: &at, WorkerLabel: label, ClaimedAt: claimed}}
}

func TestGroupPlacesAWorkerByItsLeases(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	recent := []ops.AttemptView{endedAt(now.Add(-2*time.Hour), nil, now)}
	old := []ops.AttemptView{endedAt(now.Add(-30*time.Hour), nil, now)}
	for want, got := range map[string]string{
		workers.GroupWorking: workers.Group(true, true, nil, now),
		workers.GroupStalled: workers.Group(true, false, recent, now),
		workers.GroupIdle:    workers.Group(false, false, recent, now),
		workers.GroupNotSeen: workers.Group(false, false, old, now),
	} {
		if got != want {
			t.Errorf("want %s, got %s", want, got)
		}
	}
}

func TestLabelIsTheLatestAttemptsWorkerLabel(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	older, newer := "alpha tab 1", "alpha tab 2"
	open := []ops.AttemptView{endedAt(now, &newer, now)}
	ended := []ops.AttemptView{endedAt(now, &older, now.Add(-time.Hour)), endedAt(now, nil, now.Add(time.Hour))}
	if got := workers.Label(open, ended); got != newer || workers.Label(nil, nil) != nil {
		t.Errorf("label: %v", got)
	}
}
