package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/zbmowrey/ergon/database/bridge"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// Services is the composition root's result (01#2): the core, built once, and the ports it was
// built with, so a shell test can rebuild it with one port replaced.
type Services struct {
	Core  *ops.Core
	Ports ops.Ports
}

// New builds the core and fills its ports (SP-3, SP-4, SP-6, SP-7).
func New(env *config.Env, app *laravel.App) Services {
	ports := Ports()
	core, err := ops.New(ports)
	if err != nil {
		panic(err) // every port is set above; a missing one is a wiring bug
	}
	return Services{Core: core, Ports: ports}
}

// Ports returns the production ports.
func Ports() ops.Ports {
	store := postgres.New(func(ctx context.Context) postgres.DBTX { return db.From(ctx) })
	return ops.Ports{
		Clock:   systemClock{},
		IDs:     uuidV7{},
		Unit:    bridge.Unit{Attempts: bridge.DefaultAttempts},
		Signals: logSignals{},
		Probes:  store,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

type uuidV7 struct{}

func (uuidV7) New() uuid.UUID { return uuid.Must(uuid.NewV7()) }

// logSignals stands in for the signal adapter until W1-09 builds it (SP-6): it logs each
// committed signal and sends nothing.
type logSignals struct{}

func (logSignals) Committed(ctx context.Context, signals []ops.Signal) {
	for _, s := range signals {
		slog.DebugContext(ctx, "signal committed", "action", s.Action, "id", s.ID.String())
	}
}
