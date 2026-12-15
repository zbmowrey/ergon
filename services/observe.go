package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/log"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/services/metrics"
)

// MetricsAddrEnv names the metrics listener's address (10#3, D-38). Unset: no listener. Each
// long-running process given one serves its own series there (W1-16c: web and worker).
const MetricsAddrEnv = "METRICS_ADDR"

// Surfaces, the surface label of the HTTP series (10#7).
const (
	SurfacePage = "page"
	SurfaceAPI  = "api"
	SurfaceMCP  = "mcp"
)

// logActor puts the actor id on every later log line of the request (S-19 criterion 1). The
// framework's JSON lines carry it under "context".
func logActor(ctx context.Context, actor uuid.UUID) context.Context {
	return log.With(ctx, "actor_id", actor.String())
}

func countTool(tool, outcome string) { metrics.MCPToolCalls.Inc(tool, outcome) }

// joinRequestID hands the framework's request id, the one its log lines carry, to transport,
// so the X-Request-Id answer, the log lines and the caller record share it (W1-16b).
func joinRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := web.RequestID(r.Context()); id != "" {
			r = r.WithContext(transport.WithRequestID(r.Context(), id))
		}
		next.ServeHTTP(w, r)
	})
}

// observed counts and times each request a plain handler answers.
func observed(surface string, route func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		record(surface, route(r), rec.status(), time.Since(started))
	})
}

func record(surface, route string, status int, elapsed time.Duration) {
	metrics.HTTPRequests.Inc(surface, route, metrics.StatusClass(status))
	metrics.HTTPDuration.Observe(elapsed.Seconds(), surface)
}

// restRoute is the REST route pattern a request matches ("POST /api/v1/tasks"), or
// "unmatched": never the raw path, which would put ids in a label.
func restRoute() func(*http.Request) string {
	mux := http.NewServeMux()
	for _, rt := range rest.Routes() {
		mux.Handle(rt.Method+" "+rest.Prefix+rt.Path, http.NotFoundHandler())
	}
	return func(r *http.Request) string {
		if _, pattern := mux.Handler(r); pattern != "" {
			return pattern
		}
		return "unmatched"
	}
}

func fixedRoute(pattern string) func(*http.Request) string {
	return func(*http.Request) string { return pattern }
}

// statusRecorder remembers the status a plain handler wrote. Unwrap keeps
// http.ResponseController (flush, deadlines) working through it.
type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.code == 0 {
		s.code = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.code == 0 {
		s.code = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (s *statusRecorder) status() int {
	if s.code == 0 {
		return http.StatusOK
	}
	return s.code
}

// PageMetrics counts and times the framework's own routes (pages, and /api/version): the
// global stack has no route yet, so bootstrap adds it to the web and API stacks.
type PageMetrics struct{}

// Handle records the answer's status and time under the matched route's pattern.
func (PageMetrics) Handle(r *web.Request, next web.Next) *web.Response {
	started := time.Now()
	res := next(r)
	route := r.Route().URI
	surface := SurfacePage
	if strings.HasPrefix(route, "/api/") || route == "/api" {
		surface = SurfaceAPI
	}
	if route == "" {
		route = "unmatched"
	}
	status := http.StatusOK
	if res != nil && res.Status != 0 {
		status = res.Status
	}
	record(surface, route, status, time.Since(started))
	return res
}

var metricsOnce sync.Once //nolint:gochecknoglobals // once-only guard for the metrics listener, one per process

// startMetrics starts this process's metrics listener when METRICS_ADDR is set, once, for the
// life of the process. A listener that cannot bind is logged, not fatal: the pages and the API
// matter more than their metrics, and the down alert sees the missing target.
func startMetrics(env *config.Env, app *laravel.App) {
	addr := env.String(MetricsAddrEnv, "")
	if addr == "" || !servesMetrics(os.Args[1:]) {
		return
	}
	metricsOnce.Do(func() {
		ctx := context.Background()
		RegisterScrapeValues(metrics.Default, ScrapeSources{
			Pool:       func() *sql.DB { return db.From(app.Context(ctx)).Pool() },
			ReverbAddr: reverbAddr(env.String("REVERB_HOST", ""), env.String("REVERB_PORT", "")),
		})
		if _, err := metrics.Listen(ctx, addr, metrics.Default); err != nil {
			slog.ErrorContext(ctx, "metrics listener not started", "addr", addr, "error", err)
		}
	})
}

// metricsCommands are the long-running processes that serve metrics (10#7: web and worker).
// A console command such as user:owner-login, run with kubectl exec beside the web process,
// shares its environment and would otherwise try to bind the same address.
var metricsCommands = map[string]bool{"serve": true, "queue:work": true} //nolint:gochecknoglobals // fixed set

// servesMetrics reports whether the command in args (os.Args without the program) is one of
// the processes that serve metrics.
func servesMetrics(args []string) bool {
	return len(args) > 0 && metricsCommands[args[0]]
}

func reverbAddr(host, port string) string {
	if host == "" || port == "" {
		return ""
	}
	return net.JoinHostPort(host, port)
}

// ScrapeSources are what the values read at scrape time read from.
type ScrapeSources struct {
	// Pool is the database pool; nil (or a panic: no database configured) leaves the pool and
	// queue series out.
	Pool func() *sql.DB
	// ReverbAddr is the address the publishers reach the socket server on; "" leaves
	// ergon_reverb_up out.
	ReverbAddr string
	// Tables, when set, is what the task and attachment series read through instead of Pool
	// (a test's transaction); nil reads through Pool.
	Tables func() Queryer
}

// Queryer runs the read queries of the series read from Ergon's tables.
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// scrapeTimeout bounds each read a scrape makes.
const scrapeTimeout = 2 * time.Second

// jobsTable is the framework's database queue table (DB_QUEUE_TABLE's default).
const jobsTable = "jobs"

// RegisterScrapeValues registers on reg the series read at scrape time: the database pool, the
// queue's waiting jobs, tasks by status, the attachment bytes and their cap, and whether the
// socket server answers (10#7).
func RegisterScrapeValues(reg *metrics.Registry, src ScrapeSources) {
	pool := func() (p *sql.DB) {
		defer func() {
			if recover() != nil {
				p = nil
			}
		}()
		return src.Pool()
	}
	stats := func() (sql.DBStats, bool) {
		if p := pool(); p != nil {
			return p.Stats(), true
		}
		return sql.DBStats{}, false
	}
	reg.NewGaugeFunc("ergon_db_pool_in_use", "Database connections in use.", func() (float64, bool) {
		s, ok := stats()
		return float64(s.InUse), ok
	})
	reg.NewGaugeFunc("ergon_db_pool_open", "Database connections open.", func() (float64, bool) {
		s, ok := stats()
		return float64(s.OpenConnections), ok
	})
	reg.NewCounterFunc("ergon_db_pool_wait_seconds_total", "Time spent waiting for a database connection, in seconds.", func() (float64, bool) {
		s, ok := stats()
		return s.WaitDuration.Seconds(), ok
	})

	waiting := func() (count int64, oldest time.Time, ok bool) {
		p := pool()
		if p == nil {
			return 0, time.Time{}, false
		}
		ctx, cancel := context.WithTimeout(context.Background(), scrapeTimeout)
		defer cancel()
		var first sql.NullTime
		err := p.QueryRowContext(ctx, "select count(*), min(available_at) from "+jobsTable+
			" where reserved_at is null and available_at <= now()").Scan(&count, &first)
		if err != nil {
			return 0, time.Time{}, false
		}
		return count, first.Time, true
	}
	reg.NewGaugeFunc("ergon_queue_jobs_waiting", "Queue jobs ready to run and not yet picked up.", func() (float64, bool) {
		n, _, ok := waiting()
		return float64(n), ok
	})
	reg.NewGaugeFunc("ergon_queue_oldest_waiting_seconds", "Age of the oldest queue job ready to run and not picked up, in seconds (0 when none).", func() (float64, bool) {
		n, oldest, ok := waiting()
		if !ok || n == 0 {
			return 0, ok
		}
		return time.Since(oldest).Seconds(), true
	})

	registerStoreValues(reg, tablesOf(src.Tables, pool))

	if src.ReverbAddr == "" {
		return
	}
	reg.NewGaugeFunc("ergon_reverb_up", "1 when the socket server accepts a connection on the publishers' address, else 0.", func() (float64, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), scrapeTimeout)
		defer cancel()
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", src.ReverbAddr)
		if err != nil {
			return 0, true
		}
		_ = conn.Close()
		return 1, true
	})
}

// registerStoreValues registers the series read from Ergon's own tables at scrape time (10#7,
// W4-03): tasks by status (every status, 0 when none), the bytes of stored files (removed ones
// included: their chunks stay, as attachments.max_total_bytes counts them) and that cap.
func registerStoreValues(reg *metrics.Registry, tables func() Queryer) {
	query := func(read func(ctx context.Context, q Queryer) error) bool {
		q := tables()
		if q == nil {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), scrapeTimeout)
		defer cancel()
		return read(ctx, q) == nil
	}
	reg.NewLabelledGaugeFunc("ergon_tasks", "Tasks, by status.", "status", func() (map[string]float64, bool) {
		counts := map[string]float64{}
		for _, s := range taskStatuses {
			counts[string(s)] = 0
		}
		return counts, query(func(ctx context.Context, q Queryer) error { return countTasks(ctx, q, counts) })
	})
	reg.NewCounterFunc("ergon_claims_total", "Attempts claimed since Ergon began (every attempt row).", func() (float64, bool) {
		var n int64
		ok := query(func(ctx context.Context, q Queryer) error {
			return q.QueryRowContext(ctx, "select count(*) from attempts").Scan(&n)
		})
		return float64(n), ok
	})
	reg.NewCounterFunc("ergon_heartbeats_total", "Heartbeats accepted since Ergon began (the attempts' heartbeat counts).", func() (float64, bool) {
		var n int64
		ok := query(func(ctx context.Context, q Queryer) error {
			return q.QueryRowContext(ctx, "select coalesce(sum(heartbeat_count), 0)::bigint from attempts").Scan(&n)
		})
		return float64(n), ok
	})
	reg.NewGaugeFunc("ergon_oldest_heartbeat_age_seconds", "Age in seconds of the oldest last heartbeat (or claim, before the first) among open attempts that hold a lease; 0 when none.", func() (float64, bool) {
		var age float64
		ok := query(func(ctx context.Context, q Queryer) error {
			return q.QueryRowContext(ctx, "select coalesce(max(extract(epoch from now() - coalesce(last_heartbeat_at, claimed_at))), 0)::float8 from attempts where state in ('claimed', 'running')").Scan(&age)
		})
		return age, ok
	})
	reg.NewGaugeFunc("ergon_attachment_bytes", "Bytes of stored attachment files, removed ones included (their chunks stay).", func() (float64, bool) {
		var total int64
		ok := query(func(ctx context.Context, q Queryer) error {
			return q.QueryRowContext(ctx, "select coalesce(sum(size_bytes), 0)::bigint from attachments where kind = 'file'").Scan(&total)
		})
		return float64(total), ok
	})
	reg.NewGaugeFunc("ergon_attachment_cap_bytes", "The setting attachments.max_total_bytes: the most stored file bytes the instance takes.", func() (float64, bool) {
		var most int64
		ok := query(func(ctx context.Context, q Queryer) (err error) { most, err = filesCap(ctx, q); return err })
		return float64(most), ok
	})
}

// tablesOf is what the table series read through: the given source, else the pool.
func tablesOf(given func() Queryer, pool func() *sql.DB) func() Queryer {
	return func() Queryer {
		if given != nil {
			return given()
		}
		if p := pool(); p != nil {
			return p
		}
		return nil
	}
}

// countTasks fills counts with the number of tasks in each known status.
func countTasks(ctx context.Context, q Queryer, counts map[string]float64) error {
	rows, err := q.QueryContext(ctx, "select status, count(*) from tasks group by status")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			return err
		}
		if _, known := counts[status]; known {
			counts[status] = float64(n)
		}
	}
	return rows.Err()
}

// filesCap is the setting attachments.max_total_bytes: as set, else its default.
func filesCap(ctx context.Context, q Queryer) (int64, error) {
	most := defaultFilesCap()
	var raw []byte
	err := q.QueryRowContext(ctx, "select value from settings where key = $1", domain.LimitFilesTotal).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return most, nil
	}
	if err != nil {
		return 0, err
	}
	return most, json.Unmarshal(raw, &most)
}

// taskStatuses are the statuses ergon_tasks reports, each even when no task has it.
var taskStatuses = []domain.Status{ //nolint:gochecknoglobals // a read-only table of the status enum
	domain.StatusInbox, domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress, domain.StatusNeedsOwner,
	domain.StatusBlocked, domain.StatusInReview, domain.StatusDone, domain.StatusDropped,
}

// defaultFilesCap is attachments.max_total_bytes's default, for an instance that never set it.
func defaultFilesCap() int64 {
	for _, d := range domain.Settings() {
		if d.Key == domain.LimitFilesTotal {
			if v, ok := d.Default.(int64); ok {
				return v
			}
		}
	}
	return 0
}
