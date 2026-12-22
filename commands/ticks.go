package commands

import (
	"context"
	"log/slog"
	"time"

	laravel "go.laravel.com"

	"github.com/zbmowrey/ergon/services"
)

// The two ticks of docs/01-architecture.md section 3 (AR-10, SP-9). The lease sweep runs
// lease.sweep (CL-8, W4-01); housekeeping prunes the expired idempotency records (IK-7).
const (
	// SweepEvery is lease.sweep_seconds (02#settings).
	SweepEvery = 30 * time.Second
	// HousekeepingEvery is the housekeeping tick's interval.
	HousekeepingEvery = time.Hour
)

// Ticks run lease-sweep in the server only and housekeeping in the worker only (B4).
var Ticks = []laravel.Tick{ //nolint:gochecknoglobals // the tick list is the registration the Laravel Go scaffold reads; it is never written after init
	{Name: "lease-sweep", Every: SweepEvery, When: laravel.Host.IsServer, Run: LeaseSweep},
	{Name: "housekeeping", Every: HousekeepingEvery, When: laravel.Host.IsWorker, Run: Housekeeping},
}

// LeaseSweep ends expired attempts (CL-8); the core ends nothing for one heartbeat interval
// after the server started (S-11 criterion 3).
func LeaseSweep(ctx context.Context) error {
	s := services.From(ctx)
	n, err := s.Core.SweepLeases(ctx, s.StartedAt)
	if err != nil {
		return err
	}
	slog.DebugContext(ctx, "lease-sweep: ran", "ended", n)
	return nil
}

// Housekeeping deletes the idempotency records past their retention (01#3, IK-7).
func Housekeeping(ctx context.Context) error {
	n, err := services.From(ctx).Core.PruneIdempotency(ctx)
	if err != nil {
		return err
	}
	slog.DebugContext(ctx, "housekeeping: ran", "pruned", n)
	return nil
}
