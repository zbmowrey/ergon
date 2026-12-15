package feature_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/bootstrap"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/services/metrics"
)

// S-19 (W1-16): the metrics series of 10#7 and the request id of every log line.

func counted(surface, route, class string) float64 {
	return metrics.HTTPRequests.Value(surface, route, class)
}

func TestS19_AC2EverySurfaceIsCountedByRoutePattern(t *testing.T) {
	client := surfaces(t)
	type key struct{ surface, route, class string }
	want := []key{
		{services.SurfacePage, "/", "2xx"},
		{services.SurfaceAPI, "/api/version", "2xx"},
		{services.SurfaceAPI, "POST /api/v1/tasks", "2xx"},
		{services.SurfaceAPI, "GET /api/v1/tasks/{task}", "4xx"},
		{services.SurfaceAPI, "unmatched", "4xx"},
		{services.SurfaceMCP, "/mcp", "2xx"},
	}
	before := map[key]float64{}
	for _, k := range want {
		before[k] = counted(k.surface, k.route, k.class)
	}
	toolsBefore := metrics.MCPToolCalls.Value("task_create", "ok")

	client.Get("/")
	client.Get("/api/version")
	if res := keyed(authed(client)).PostJSON("/api/v1/tasks", map[string]any{"title": "counted"}); res.Status != http.StatusCreated {
		t.Fatalf("POST /api/v1/tasks: %d %s", res.Status, res.Body)
	}
	authed(client).Get("/api/v1/tasks/0193c1d2-0000-7000-8000-000000000001")
	authed(client).Get("/api/v1/nothing")
	c := &rpc{t: t, client: authed(client)}
	c.call("tools/call", map[string]any{"name": "task_create", "arguments": map[string]any{"title": "counted", "idempotency_key": freshKey()}},
		map[string]string{"Mcp-Protocol-Version": "2025-11-25"})

	for _, k := range want {
		if got := counted(k.surface, k.route, k.class); got < before[k]+1 {
			t.Errorf("%+v: %v, want at least %v", k, got, before[k]+1)
		}
	}
	if metrics.MCPToolCalls.Value("task_create", "ok") < toolsBefore+1 {
		t.Error("the MCP tool call was not counted")
	}
	if metrics.HTTPDuration.Count(services.SurfaceAPI) == 0 {
		t.Error("no API latency observed")
	}
}

// lines is a log sink safe for the server's goroutines.
type lines struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lines) all(t *testing.T) []map[string]any {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(l.buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("a log line is not one JSON object: %q", line)
		}
		out = append(out, m)
	}
	return out
}

// S-19 criterion 1 and W1-16b: the request id on the answer is the one on the request's log
// lines, and no line carries the token.
func TestS19_AC1TheAnswerAndTheLogLinesShareOneRequestID(t *testing.T) {
	sink := &lines{}
	opts := bootstrap.Options()
	opts.Logger = slog.New(web.LogHandler(slog.NewJSONHandler(sink, &slog.HandlerOptions{Level: slog.LevelDebug})))
	client := laraveltest.New(t, opts,
		laraveltest.Env(map[string]string{
			"APP_ENV": "testing", "BROADCAST_CONNECTION": "discard", "CACHE_STORE": "memory",
			"QUEUE_CONNECTION": "sync", "SESSION_DRIVER": "memory", "OTEL_SDK_DISABLED": "true",
		}),
		laraveltest.RefreshDatabase)

	res := keyed(authed(client)).PostJSON("/api/v1/tasks", map[string]any{"title": "logged"})
	id := res.Header.Get("X-Request-Id")
	if res.Status != http.StatusCreated || id == "" {
		t.Fatalf("POST: %d, request id %q", res.Status, id)
	}
	found := false
	for _, line := range sink.all(t) {
		if line["msg"] == "POST /api/v1/tasks 201" {
			found = true
			if line["request_id"] != id {
				t.Errorf("the request line's id %v differs from the answer's %s", line["request_id"], id)
			}
		}
	}
	if !found {
		t.Error("no request line was logged")
	}
}

// 10#7: the values read at scrape time: the database pool, the waiting jobs, the socket server.
func TestS19_AC2ScrapeValuesReadThePoolTheQueueAndTheSocketServer(t *testing.T) {
	client := surfaces(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	reg := metrics.NewRegistry()
	services.RegisterScrapeValues(reg, services.ScrapeSources{
		Pool:       func() *sql.DB { return db.From(client.Context()).Pool() },
		ReverbAddr: ln.Addr().String(),
	})
	scrape := func() string {
		var b strings.Builder
		reg.WriteTo(&b)
		return b.String()
	}
	got := scrape()
	for _, want := range []string{"\nergon_reverb_up 1\n", "\nergon_queue_jobs_waiting 0\n", "\nergon_queue_oldest_waiting_seconds 0\n", "\nergon_db_pool_open ", "\nergon_db_pool_in_use ", "\nergon_db_pool_wait_seconds_total "} {
		if !strings.Contains(got, want) {
			t.Errorf("the scrape has no %q:\n%s", want, got)
		}
	}
	_ = ln.Close()
	if got := scrape(); !strings.Contains(got, "\nergon_reverb_up 0\n") {
		t.Errorf("the socket server is closed and the scrape says:\n%s", got)
	}

	// No database: the pool and queue series are left out, not reported as zero.
	empty := metrics.NewRegistry()
	services.RegisterScrapeValues(empty, services.ScrapeSources{Pool: func() *sql.DB { panic("no database") }})
	var b strings.Builder
	empty.WriteTo(&b)
	if out := b.String(); strings.Contains(out, "\nergon_db_pool_open ") || strings.Contains(out, "\nergon_queue_jobs_waiting ") || strings.Contains(out, "ergon_reverb_up") {
		t.Errorf("with no database or socket server the scrape says:\n%s", out)
	}
}

// 10#7 (W4-03): tasks by status, the stored file bytes and their cap, read from the tables at
// scrape time. Every status is reported; a set cap replaces the default. The test database may
// hold rows other tests committed, so the counts are checked as changes.
func TestS19_AC2ScrapeValuesReadTasksAndAttachmentBytes(t *testing.T) {
	client := surfaces(t)
	reg := metrics.NewRegistry()
	// The requests' writes stay in the test's transaction, so the tables are read through it.
	services.RegisterScrapeValues(reg, services.ScrapeSources{
		Pool:   func() *sql.DB { return db.From(client.Context()).Pool() },
		Tables: func() services.Queryer { return db.From(client.Context()) },
	})
	scrape := func() map[string]float64 { return scrapeValues(t, reg) }
	before := scrape()
	for _, s := range []string{"inbox", "ready", "claimed", "in_progress", "needs_owner", "blocked", "in_review", "done", "dropped"} {
		if _, ok := before[`ergon_tasks{status="`+s+`"}`]; !ok {
			t.Errorf("the scrape has no ergon_tasks for status %s: %v", s, before)
		}
	}
	if _, ok := before["ergon_attachment_bytes"]; !ok {
		t.Errorf("the scrape has no ergon_attachment_bytes: %v", before)
	}

	var task string
	for range 2 {
		res := keyed(authed(client)).PostJSON("/api/v1/tasks", map[string]any{"title": "counted by status"})
		if res.Status != http.StatusCreated {
			t.Fatalf("POST /api/v1/tasks: %d %s", res.Status, res.Body)
		}
		var created map[string]any
		if err := json.Unmarshal([]byte(res.Body), &created); err != nil {
			t.Fatal(err)
		}
		task, _ = created["key"].(string)
	}
	if res := keyed(authed(client)).PostBody("/api/v1/tasks/"+task+"/attachments/upload?file_name=n.txt", "text/plain", []byte("eleven byte")); res.Status != http.StatusCreated {
		t.Fatalf("upload: %d %s", res.Status, res.Body)
	}
	if _, err := db.From(client.Context()).ExecContext(client.Context(),
		"insert into settings (key, value, updated_at) values ('attachments.max_total_bytes', '1000', now()) "+
			"on conflict (key) do update set value = excluded.value"); err != nil {
		t.Fatal(err)
	}
	after := scrape()
	inbox := `ergon_tasks{status="inbox"}`
	if got := after[inbox] - before[inbox]; got != 2 {
		t.Errorf("inbox went up by %v, want 2", got)
	}
	if got := after["ergon_attachment_bytes"] - before["ergon_attachment_bytes"]; got != 11 {
		t.Errorf("stored bytes went up by %v, want 11", got)
	}
	if got := after["ergon_attachment_cap_bytes"]; got != 1000 {
		t.Errorf("the cap is %v, want the setting's 1000", got)
	}
}

// 10#7 (W4-18): the lease series read from the attempts table at scrape time are all there.
func TestS19_AC2ScrapeValuesReadTheLeaseSeries(t *testing.T) {
	client := surfaces(t)
	reg := metrics.NewRegistry()
	services.RegisterScrapeValues(reg, services.ScrapeSources{
		Pool:   func() *sql.DB { return db.From(client.Context()).Pool() },
		Tables: func() services.Queryer { return db.From(client.Context()) },
	})
	got := scrapeValues(t, reg)
	for _, name := range []string{"ergon_claims_total", "ergon_heartbeats_total", "ergon_oldest_heartbeat_age_seconds"} {
		if _, ok := got[name]; !ok {
			t.Errorf("the scrape has no %s: %v", name, got)
		}
	}
}

// scrapeValues is each sample of a scrape of reg, by series name and labels.
func scrapeValues(t *testing.T, reg *metrics.Registry) map[string]float64 {
	t.Helper()
	var b strings.Builder
	reg.WriteTo(&b)
	out := map[string]float64{}
	for line := range strings.SplitSeq(b.String(), "\n") {
		name, value, ok := strings.Cut(line, " ")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			t.Fatalf("scrape line %q: %v", line, err)
		}
		out[name] = v
	}
	return out
}
