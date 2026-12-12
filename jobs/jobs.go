// Package jobs lists the queued job types the worker can run.
package jobs

import "github.com/zbmowrey/ergon/realtime"

// All lists the job types registered with the queue.
var All = []any{ //nolint:gochecknoglobals // framework registry the Laravel Go scaffold reads at startup; never written after init
	realtime.Publish{},
}
