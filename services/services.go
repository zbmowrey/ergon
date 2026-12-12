package services

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/zbmowrey/ergon/database/bridge"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/store/postgres"
	"github.com/zbmowrey/ergon/internal/transport"
)

// ProbeTokenEnv names the environment variable that holds phase 1's one bearer value
// (docs/11-roadmap.md section 4.2). Unset or empty refuses every REST and MCP request. Real
// tokens are S-02 in phase 2, which deletes this with the probe.
const ProbeTokenEnv = "ERGON_PROBE_TOKEN"

// ProbeActor is the actor a request with the probe token speaks as (phase 1 has no actors table).
var ProbeActor = uuid.NewSHA1(uuid.NameSpaceURL, []byte("urn:ergon:actor:probe"))

// Services is the composition root's result (01#2): the core, built once, the ports it was
// built with (so a shell test can rebuild it with one port replaced), and the two plain
// handlers the shell mounts on bare routes (SP-2). routes/bare.go reads REST and MCP from the
// request's context at each request (B1), so a test may replace either.
type Services struct {
	Core  *ops.Core
	Ports ops.Ports
	REST  http.Handler
	MCP   http.Handler
}

// New builds the core and fills its ports (SP-3, SP-4, SP-6, SP-7).
func New(env *config.Env, app *laravel.App) Services {
	ports := Ports()
	core, err := ops.New(ports)
	if err != nil {
		panic(err) // every port is set above; a missing one is a wiring bug
	}
	cfg := transport.Config{Token: env.String(ProbeTokenEnv, ""), Actor: ProbeActor}
	return Services{Core: core, Ports: ports, REST: rest.New(core, cfg), MCP: mcp.New(core, cfg)}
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

		ProbeFiles: store,
		Blobs:      store,
		Media:      sniffer{},
	}
}

// sniffer is the media sniffer port: the standard library's detector (01#6).
type sniffer struct{}

func (sniffer) Detect(head []byte) string { return http.DetectContentType(head) }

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
