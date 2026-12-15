package services

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/services/metrics"
)

// S-19 criterion 1: after the guard, the request's log lines carry the actor id.
func TestS19_AC1LogLinesCarryTheActorID(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(web.LogHandler(slog.NewJSONHandler(&buf, nil)))
	actor := uuid.MustParse("00000000-0000-7000-8000-0000000000ab")
	logger.InfoContext(logActor(context.Background(), actor), "after the guard")
	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON object: %q", buf.String())
	}
	if line["actor_id"] != actor.String() {
		t.Errorf("line %v has no actor_id %s", line, actor)
	}
}

func TestTheStatusRecorderKeepsTheFirstStatus(t *testing.T) {
	cases := []struct {
		name  string
		write func(w http.ResponseWriter)
		want  int
	}{
		{"nothing written", func(http.ResponseWriter) {}, http.StatusOK},
		{"a body only", func(w http.ResponseWriter) { _, _ = w.Write([]byte("x")) }, http.StatusOK},
		{"a status", func(w http.ResponseWriter) { w.WriteHeader(http.StatusTeapot); w.WriteHeader(http.StatusOK) }, http.StatusTeapot},
	}
	for _, c := range cases {
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
		c.write(rec)
		if rec.status() != c.want {
			t.Errorf("%s: %d, want %d", c.name, rec.status(), c.want)
		}
		if rec.Unwrap() == nil {
			t.Errorf("%s: Unwrap lost the writer", c.name)
		}
	}
}

func TestRESTRoutesAreLabelledByPatternNeverByPath(t *testing.T) {
	route := restRoute()
	cases := map[string]string{
		"POST /api/v1/tasks":              "POST /api/v1/tasks",
		"GET /api/v1/tasks/ERG-1":         "GET /api/v1/tasks/{task}",
		"GET /api/v1/tasks/ERG-1/history": "GET /api/v1/tasks/{task}/history",
		"GET /api/v1/events?after_seq=1":  "GET /api/v1/events",
		"GET /api/v1/nothing/here":        "unmatched",
		"DELETE /api/v1/tasks":            "unmatched",
	}
	for req, want := range cases {
		method, path, _ := bytes.Cut([]byte(req), []byte(" "))
		if got := route(httptest.NewRequest(string(method), string(path), nil)); got != want {
			t.Errorf("%s: %q, want %q", req, got, want)
		}
	}
	if got := fixedRoute("/mcp")(httptest.NewRequest(http.MethodPost, "/mcp", nil)); got != "/mcp" {
		t.Errorf("fixed route %q", got)
	}
}

func TestObservedCountsAndTimesEachAnswer(t *testing.T) {
	h := observed(SurfaceMCP, fixedRoute("/test-observed"), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	before := metrics.HTTPRequests.Value(SurfaceMCP, "/test-observed", "5xx")
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if got := metrics.HTTPRequests.Value(SurfaceMCP, "/test-observed", "5xx"); got != before+1 {
		t.Errorf("5xx count %v, want %v", got, before+1)
	}
	countTool("task_create", "ok")
	if metrics.MCPToolCalls.Value("task_create", "ok") < 1 {
		t.Error("countTool did not count")
	}
}

func TestReverbAddrNeedsHostAndPort(t *testing.T) {
	if reverbAddr("", "8081") != "" || reverbAddr("127.0.0.1", "") != "" || reverbAddr("127.0.0.1", "8081") != "127.0.0.1:8081" {
		t.Error("reverbAddr")
	}
}

// Console commands share the web process's environment; only serve and queue:work bind the
// metrics listener, so user:owner-login logs no "metrics listener not started" line.
func TestOnlyTheServingProcessesStartTheMetricsListener(t *testing.T) {
	cases := map[string]struct {
		args []string
		want bool
	}{
		"serve":            {[]string{"serve", "--quiet"}, true},
		"queue:work":       {[]string{"queue:work", "--quiet"}, true},
		"user:owner-login": {[]string{"user:owner-login", "owner@example.com"}, false},
		"migrate":          {[]string{"migrate", "--force"}, false},
		"no command":       {nil, false},
	}
	for name, c := range cases {
		if got := servesMetrics(c.args); got != c.want {
			t.Errorf("%s: servesMetrics(%q) = %v, want %v", name, c.args, got, c.want)
		}
	}
}

// W4-03a: an instance that never set attachments.max_total_bytes reports its default, 5 GiB.
func TestTheFilesCapDefaultsToTheSettingsDefault(t *testing.T) {
	if got := defaultFilesCap(); got != 5368709120 {
		t.Errorf("default cap %d, want 5368709120", got)
	}
}
