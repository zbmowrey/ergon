package listeners

import (
	"context"
	"strings"

	"go.laravel.com/queue"

	"github.com/zbmowrey/ergon/services/metrics"
)

// CountJobProcessed counts each finished job attempt by job and outcome: succeeded, released,
// deleted, debounced, missing_models, retrying, or failed for a job that failed for good, which
// the queue-failing alert reads (10#7). The framework's JobFailed comes with the same attempt's
// JobProcessed, so it is not counted again.
func CountJobProcessed(_ context.Context, e queue.JobProcessed) error {
	metrics.QueueJobs.Inc(e.Job.Name, strings.ReplaceAll(e.Outcome.String(), " ", "_"))
	return nil
}
