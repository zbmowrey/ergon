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
		"POST /api/v1/probes":                           "POST /api/v1/probes",
		"GET /api/v1/probes/0193c1d2-aaaa":              "GET /api/v1/probes/{probe}",
		"GET /api/v1/probe-files/0193c1d2-bbbb/content": "GET /api/v1/probe-files/{file}/content",
		"GET /api/v1/nothing/here":                      "unmatched",
		"DELETE /api/v1/probes":                         "unmatched",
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
	countTool("probe_write", "ok")
	if metrics.MCPToolCalls.Value("probe_write", "ok") < 1 {
		t.Error("countTool did not count")
	}
}

func TestReverbAddrNeedsHostAndPort(t *testing.T) {
	if reverbAddr("", "8081") != "" || reverbAddr("127.0.0.1", "") != "" || reverbAddr("127.0.0.1", "8081") != "127.0.0.1:8081" {
		t.Error("reverbAddr")
	}
}
