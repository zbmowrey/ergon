package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/queue"

	"github.com/zbmowrey/ergon/events"
	"github.com/zbmowrey/ergon/listeners"
	"github.com/zbmowrey/ergon/services/metrics"
)

// 10#7: each finished job attempt is counted by job and outcome; failed is what the
// queue-failing alert reads.
func TestS19_AC2JobAttemptsAreCountedByOutcome(t *testing.T) {
	ctx := context.Background()
	for _, o := range []queue.Outcome{queue.Succeeded, queue.Failed, queue.MissingModels} {
		if err := listeners.CountJobProcessed(ctx, queue.JobProcessed{Job: queue.JobInfo{Name: "test.job"}, Outcome: o}); err != nil {
			t.Fatal(err)
		}
	}
	for _, outcome := range []string{"succeeded", "failed", "missing_models"} {
		if got := metrics.QueueJobs.Value("test.job", outcome); got != 1 {
			t.Errorf("%s: %v, want 1", outcome, got)
		}
	}
	if err := listeners.HandleExample(ctx, events.ExampleEvent{}); err != nil {
		t.Error(err)
	}
}
