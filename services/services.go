package services

import (
	"context"
	"time"

	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/zbmowrey/ergon/database/bridge"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres"
	"github.com/zbmowrey/ergon/realtime"
)

// Services is the composition root's result (01#2): the core, built once, and the ports it was
// built with, so a shell test can rebuild it with one port replaced.
type Services struct {
	Core  *ops.Core
	Ports ops.Ports
	// StartedAt is when this process built its services: the lease sweep's grace counts from it.
	StartedAt time.Time
}

// New builds the core and fills its ports (SP-3, SP-4, SP-6, SP-7).
func New(env *config.Env, app *laravel.App) Services {
	ports := Ports()
	core, err := ops.New(ports)
	if err != nil {
		panic(err) // every port is set above; a missing one is a wiring bug
	}
	return Services{Core: core, Ports: ports, StartedAt: time.Now()}
}

// Ports returns the production ports.
func Ports() ops.Ports {
	store := postgres.New(func(ctx context.Context) postgres.DBTX { return db.From(ctx) })
	return ops.Ports{
		Clock:   systemClock{},
		IDs:     uuidV7{},
		Unit:    bridge.Unit{Attempts: bridge.DefaultAttempts},
		Signals: realtime.Adapter{},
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
