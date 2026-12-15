package metrics

// Default is the process's registry; the metrics listener serves it.
var Default = NewRegistry() //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)

// The series counted as things happen (10#7; names fixed by W1-16). Tasks by status and the
// attachment bytes are read at scrape time (services.RegisterScrapeValues, W4-03); claims,
// leases and heartbeats come with the attempts table (W4-01). No label carries an id (10#7).
var (
	// HTTPRequests counts answered requests by surface (page, api, mcp), route pattern and
	// status class (2xx to 5xx).
	HTTPRequests = Default.NewCounter("ergon_http_requests_total", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"HTTP requests answered, by surface, route pattern and status class.", "surface", "route", "status_class")
	// HTTPDuration is the time to answer, by surface.
	HTTPDuration = Default.NewHistogram("ergon_http_request_duration_seconds", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"Time to answer an HTTP request, in seconds, by surface.", LatencyBuckets, "surface")
	// MCPToolCalls counts MCP tool calls by tool and outcome (ok, refused, error).
	MCPToolCalls = Default.NewCounter("ergon_mcp_tool_calls_total", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"MCP tool calls, by tool and outcome (ok, refused, error).", "tool", "outcome")
	// QueueJobs counts finished job attempts by job name and outcome; a job that failed for
	// good is counted once more with outcome failed.
	QueueJobs = Default.NewCounter("ergon_queue_jobs_total", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"Queue job attempts, by job and outcome; failed counts jobs that failed for good.", "job", "outcome")
	// SignalPickupAge is how old a signal job is when the worker picks it up (RT-12).
	SignalPickupAge = Default.NewHistogram("ergon_signal_pickup_age_seconds", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"Age of a signal job when the worker picks it up, in seconds.",
		[]float64{0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120})
	// SignalPublishFailures counts signal publishes that failed.
	SignalPublishFailures = Default.NewCounter("ergon_signal_publish_failures_total", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"Signal publishes to the socket server that failed.")
	// SignalsDropped counts signal jobs dropped unpublished for age (RT-12).
	SignalsDropped = Default.NewCounter("ergon_signals_dropped_total", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"Signal jobs dropped unpublished because they were too old.")
	// LeaseExpiries counts the leases the sweep ended, by the lane's state at the time (lane_live
	// or lane_quiet, 10#7 FX-30). Only lane_live raises the Leases Expiring alert.
	LeaseExpiries = Default.NewCounter("ergon_lease_expiries_total", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"Leases the sweep ended, by the lane's state (lane_live, lane_quiet).", "lane_state")
	// BroadcastsPublished counts broadcasts sent to the socket server.
	BroadcastsPublished = Default.NewCounter("ergon_broadcasts_published_total", //nolint:gochecknoglobals // the process metrics registry and its series, registered once at init (10#7)
		"Broadcasts published to the socket server.")
)

func init() { //nolint:gochecknoinits // both lane states are exported from the start, so the alert's rate sees a series at 0
	LeaseExpiries.Add(0, "lane_live")
	LeaseExpiries.Add(0, "lane_quiet")
}

// StatusClass is the status class label of an HTTP status: 2xx, 3xx, 4xx or 5xx.
func StatusClass(status int) string {
	switch {
	case status >= 500:
		return "5xx"
	case status >= 400:
		return "4xx"
	case status >= 300:
		return "3xx"
	default:
		return "2xx"
	}
}
