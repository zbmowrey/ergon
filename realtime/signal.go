package realtime

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/date"
	"go.laravel.com/queue"

	"github.com/zbmowrey/ergon/internal/core/domain/panics"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services/metrics"
)

// EventName is the one broadcast event's name (06#4.1). A change to the envelope is a new name
// (RT-E4), never a new meaning under this one.
const EventName = "signal"

// MaxAge is how old a signal job may be when the worker picks it up. An older one is dropped
// unpublished: the page's resync covers it (RT-12).
const MaxAge = 60 * time.Second

// Instance is the channel every signal goes to (RT-05), and the one every page listens on.
var Instance = broadcast.Private("ergon.instance") //nolint:gochecknoglobals // the channel value is built once and only read; the scaffold registers channels by value

// TaskChannel is the channel of one task's signals (RT-05), the detail pane's.
func TaskChannel(taskID string) broadcast.Channel {
	return broadcast.Private("ergon.task." + taskID)
}

// Envelope is a signal's whole payload: the four fields of rule E-8 and no others (RT-03,
// RT-E1). It is an allow-list: nothing reaches a subscriber that is not named here.
type Envelope struct {
	TaskID      *string `json:"task_id"`
	Action      string  `json:"action"`
	Seq         *int64  `json:"seq"`
	TaskVersion *int64  `json:"task_version"`
}

// Signal is the broadcast event. Live props name it in LiveOn; only the Publish job sends it.
type Signal struct {
	Envelope Envelope
}

// BroadcastOn is the instance channel, and the task's channel when the signal names a task.
func (s Signal) BroadcastOn() []broadcast.Channel {
	channels := []broadcast.Channel{Instance}
	if s.Envelope.TaskID != nil {
		channels = append(channels, TaskChannel(*s.Envelope.TaskID))
	}
	return channels
}

// BroadcastAs is the event's name on the wire.
func (Signal) BroadcastAs() string { return EventName }

// BroadcastWith is the envelope alone, so a field added to Signal never leaks (RT-E1).
func (s Signal) BroadcastWith() any { return s.Envelope }

// BroadcastNow publishes at once: the Publish job is already the queue, and the framework's own
// delivery job would retry a failed publish (W1-09b).
func (Signal) BroadcastNow() bool { return true }

// Adapter is the core's signals port (SP-6): each committed signal becomes one queued Publish
// job. A signal that cannot be queued is logged and lost; the change is not (PL-4).
type Adapter struct{}

var _ ops.Signals = Adapter{}

// Committed queues one job per signal, after the commit that the pipeline has already made. The
// write is stored by now, so nothing here may fail it: not an error, not a context that carries
// no application (the framework panics then); either is logged and the signals are lost.
func (Adapter) Committed(ctx context.Context, signals []ops.Signal) {
	if len(signals) == 0 {
		return
	}
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "signals not queued", "count", len(signals), "panic", panics.Cause(p), "stack", panics.Stack())
		}
	}()
	queuedAt := date.Now(ctx)
	jobs := make([]any, len(signals))
	for i, s := range signals {
		jobs[i] = Publish{Envelope: EnvelopeOf(s), QueuedAt: queuedAt}
	}
	if _, err := queue.Bulk(ctx, jobs...); err != nil {
		slog.WarnContext(ctx, "signals not queued", "count", len(signals), "error", err)
	}
}

// EnvelopeOf maps a core signal to the envelope, field by field (RT-E1).
func EnvelopeOf(s ops.Signal) Envelope {
	e := Envelope{Action: s.Action, Seq: s.Seq, TaskVersion: s.TaskVersion}
	if s.TaskID != nil {
		id := s.TaskID.String()
		e.TaskID = &id
	}
	return e
}

// Publish is the queued job that publishes one signal to Reverb (06#3).
type Publish struct {
	Envelope Envelope  `json:"envelope"`
	QueuedAt time.Time `json:"queued_at"`
}

// JobName keeps queued jobs readable across a rename of the type.
func (Publish) JobName() string { return "ergon.signal.publish" }

// JobOptions gives the job one try. A failed publish is not retried (RT-12, R4).
func (Publish) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 10 * time.Second}
}

// Handle drops a signal older than MaxAge and publishes any other once (R4). A panic fails the
// job here: the worker would log its value and store it with the failed job.
func (j Publish) Handle(ctx context.Context) (err error) {
	defer func() {
		if p := recover(); p != nil {
			metrics.SignalPublishFailures.Inc()
			cause := panics.Cause(p)
			slog.ErrorContext(ctx, "signal not published", "action", j.Envelope.Action, "panic", cause, "stack", panics.Stack())
			err = queue.Fail(cause)
		}
	}()
	age := date.Now(ctx).Sub(j.QueuedAt)
	metrics.SignalPickupAge.Observe(age.Seconds())
	if age > MaxAge {
		metrics.SignalsDropped.Inc()
		slog.InfoContext(ctx, "signal dropped as too old", "action", j.Envelope.Action, "age", age.String())
		return queue.Delete()
	}
	if err := broadcast.From(ctx).Event(ctx, Signal{Envelope: j.Envelope}); err != nil {
		metrics.SignalPublishFailures.Inc()
		return queue.Fail(err)
	}
	metrics.BroadcastsPublished.Inc()
	return nil
}
