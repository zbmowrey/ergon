package services

import (
	"context"
	"crypto/rand"
	"net/http"
	"time"

	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/zbmowrey/ergon/database/bridge"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/store/postgres"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services/metrics"
)

// ProbeTokenEnv names the environment variable that holds phase 1's one bearer value
// (docs/11-roadmap.md section 4.2). Unset or empty refuses every REST and MCP request. Real
// tokens are S-02 (W2-14); this one lives on for one release as a read-only smoke actor and W2-20
// deletes it (P2-h).
const ProbeTokenEnv = "ERGON_PROBE_TOKEN" //nolint:gosec // G101: this is the name of an environment variable, not a credential

// Services is the composition root's result (01#2): the core, built once, the ports it was
// built with (so a shell test can rebuild it with one port replaced), and the two plain
// handlers the shell mounts on bare routes (SP-2). routes/bare.go reads REST and MCP from the
// request's context at each request (B1), so a test may replace either.
type Services struct {
	Core  *ops.Core
	Ports ops.Ports
	REST  http.Handler
	MCP   http.Handler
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
	// Until credentials (W2-14), the token speaks as the owner, the one actor that may do
	// everything the skeleton's smoke and the acceptance suite do (decision W2-13a); W2-14 makes it
	// the read-only smoke actor (P2-h).
	cfg := transport.Config{
		Token: env.String(ProbeTokenEnv, ""), Actor: domain.OwnerActorID(), Verify: core.Authenticate, OnActor: logActor, OnTool: countTool,
	}
	// The failed counter of each job starts at 0, so the queue-failing alert sees the first
	// failure as an increase (10#7).
	metrics.QueueJobs.Add(0, realtime.Publish{}.JobName(), "failed")
	startMetrics(env, app)
	return Services{
		Core: core, Ports: ports, StartedAt: time.Now(),
		REST: joinRequestID(observed(SurfaceAPI, restRoute(), rest.New(core, cfg))),
		MCP:  joinRequestID(observed(SurfaceMCP, fixedRoute(mcp.Path), mcp.New(core, cfg))),
	}
}

// Ports returns the production ports.
func Ports() ops.Ports {
	store := postgres.New(func(ctx context.Context) postgres.DBTX { return db.From(ctx) })
	return ops.Ports{
		Clock:   systemClock{},
		IDs:     uuidV7{},
		Unit:    bridge.Unit{Attempts: bridge.DefaultAttempts},
		Signals: realtime.Adapter{},

		Tasks:       store,
		Actors:      store,
		Lanes:       store,
		Tags:        store,
		Events:      store,
		Idempotency: store,
		Settings:    store,
		Credentials: store,
		Secrets:     cryptoSecrets{},
	}
}

// From returns the services built for the request's application.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

type cryptoSecrets struct{}

func (cryptoSecrets) Random() [32]byte {
	var r [32]byte
	_, _ = rand.Read(r[:]) // crypto/rand.Read never fails (Go 1.24)
	return r
}

type uuidV7 struct{}

func (uuidV7) New() uuid.UUID { return uuid.Must(uuid.NewV7()) }
