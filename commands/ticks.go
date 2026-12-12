package commands

import (
	"context"
	"log/slog"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"

	"github.com/zbmowrey/ergon/services"
)

// The two ticks of docs/01-architecture.md section 3 (AR-10, SP-9). In phase 1 there are no
// leases to sweep and nothing to prune, so each runs probe.count as system: a working query
// through the core from where the tick will live (W1-09c). Phase 2 swaps in lease.sweep and the
// pruning.
const (
	// SweepEvery is lease.sweep_seconds (02#settings).
	SweepEvery = 30 * time.Second
	// SweepGrace is lease.heartbeat_seconds: the sweep ends nothing for this long after a start.
	SweepGrace = 300 * time.Second
	// HousekeepingEvery is the housekeeping tick's interval.
	HousekeepingEvery = time.Hour
)

// Ticks run lease-sweep in the server only and housekeeping in the worker only (B4).
var Ticks = []laravel.Tick{ //nolint:gochecknoglobals // the tick list is the registration the Laravel Go scaffold reads; it is never written after init
	{Name: "lease-sweep", Every: SweepEvery, When: laravel.Host.IsServer, Run: LeaseSweep},
	{Name: "housekeeping", Every: HousekeepingEvery, When: laravel.Host.IsWorker, Run: Housekeeping},
}

// LeaseSweep ends expired attempts (CL-8), except during the grace after a start.
func LeaseSweep(ctx context.Context) error {
	s := services.From(ctx)
	if date.Now(ctx).Before(s.StartedAt.Add(SweepGrace)) {
		slog.DebugContext(ctx, "lease-sweep: in the grace after a start")
		return nil
	}
	n, err := s.Core.ProbeCount(ctx, services.SystemCaller("tick:lease-sweep"))
	if err != nil {
		return err
	}
	slog.DebugContext(ctx, "lease-sweep: ran", "probes", n)
	return nil
}

// Housekeeping prunes idempotency records and refreshes the flow aggregates (01#3).
func Housekeeping(ctx context.Context) error {
	n, err := services.From(ctx).Core.ProbeCount(ctx, services.SystemCaller("tick:housekeeping"))
	if err != nil {
		return err
	}
	slog.DebugContext(ctx, "housekeeping: ran", "probes", n)
	return nil
}
