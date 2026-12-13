package feature_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/zbmowrey/ergon/tests"
)

// B1 and the REST mount: a request under /api/v1 reaches the core that services.New built at
// start, through the request's context, behind the bearer check.

// field returns m[key] as a T, failing the test when the key is missing or of another type.
func field[T any](t *testing.T, m map[string]any, key string) T {
	t.Helper()
	v, ok := m[key].(T)
	if !ok {
		t.Fatalf("%q is %T (%v), want %T", key, m[key], m[key], v)
	}
	return v
}

func authed(client *laraveltest.Client) *laraveltest.Client {
	return client.WithHeader("Authorization", "Bearer "+probeToken)
}

func decode(t *testing.T, res *webtest.Response) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("the answer is not JSON (%d): %.200q", res.Status, res.Body)
	}
	return out
}

func wantProblem(t *testing.T, res *webtest.Response, status int, code string) map[string]any {
	t.Helper()
	if res.Status != status || res.Header.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("want a %d problem, got %d %s: %.300q", status, res.Status, res.Header.Get("Content-Type"), res.Body)
	}
	p := decode(t, res)
	if p["code"] != code || p["request_id"] == "" || p["request_id"] != res.Header.Get("X-Request-Id") {
		t.Errorf("problem: want code %s with the request id %s, got %v", code, res.Header.Get("X-Request-Id"), p)
	}
	return p
}

func TestB1RESTReachesTheCoreBuiltAtStart(t *testing.T) {
	client := surfaces(t)
	res := authed(client).PostJSON("/api/v1/probes", map[string]any{
		"label": "through the mount", "tags": []string{"b1"}, "payload": map[string]any{"k": 1},
		"bytes": "AAH/", "seen_at": "2026-12-12T01:02:03.456789Z",
	})
	if res.Status != http.StatusCreated {
		t.Fatalf("POST /api/v1/probes: %d %s", res.Status, res.Body)
	}
	p := decode(t, res)
	id, _ := p["id"].(string)
	if res.Header.Get("Location") != "/api/v1/probes/"+id {
		t.Errorf("Location: %q", res.Header.Get("Location"))
	}
	client.AssertDatabaseHas("probes", db.Values{"id": id, "label": "through the mount"})

	got := decode(t, authed(client).GetJSON("/api/v1/probes/"+id).AssertOK())
	if got["label"] != "through the mount" || got["bytes"] != "AAH/" || got["seen_at"] != "2026-12-12T01:02:03.456789Z" {
		t.Errorf("read back %v", got)
	}
}

func TestTheBearerCheckGuardsBothMounts(t *testing.T) {
	client := surfaces(t)
	for _, path := range []string{"/api/v1/probes", "/api/v1/nothing", "/mcp"} {
		for _, auth := range []string{"", "Bearer wrong", "Basic " + probeToken, "Bearer"} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
			req.Header.Set("Content-Type", "application/json")
			if auth != "" {
				req.Header.Set("Authorization", auth)
			}
			res := client.Do(req)
			wantProblem(t, res, http.StatusUnauthorized, "unauthenticated")
			if res.Header.Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("%s %q: WWW-Authenticate %q", path, auth, res.Header.Get("WWW-Authenticate"))
			}
		}
	}
	client.AssertDatabaseCount("probes", 0)
}

// With no token configured, every request is refused, the right one included.
func TestNoConfiguredTokenRefusesEveryRequest(t *testing.T) {
	client := tests.New(t)
	wantProblem(t, authed(client).PostJSON("/api/v1/probes", map[string]any{"label": "x"}), http.StatusUnauthorized, "unauthenticated")
}

func TestRESTAnswersItsOwnProblemsForUnknownRoutes(t *testing.T) {
	client := authed(surfaces(t))
	wantProblem(t, client.GetJSON("/api/v1/nothing/here"), http.StatusNotFound, "not_found")
	wantProblem(t, client.GetJSON("/api/v1/"), http.StatusNotFound, "not_found")
	res := client.DeleteJSON("/api/v1/probes")
	wantProblem(t, res, http.StatusMethodNotAllowed, "method_not_allowed")
	if res.Header.Get("Allow") != "POST" {
		t.Errorf("Allow: %q", res.Header.Get("Allow"))
	}
	wantProblem(t, client.PostBody("/api/v1/probes", "text/plain", []byte("label")), http.StatusUnsupportedMediaType, "unsupported_media_type")
	p := wantProblem(t, client.PostJSON("/api/v1/probes", map[string]any{"label": ""}), http.StatusUnprocessableEntity, "validation_failed")
	if errs, _ := p["errors"].([]any); len(errs) != 1 {
		t.Errorf("errors: %v", p["errors"])
	}
}

// A3 in process: /mcp on a bare route answers an MCP initialize and a tool call, stateless,
// behind the bearer check (01#13 A3; the run through the TLS proxy is W1-17's).

type rpc struct {
	t      *testing.T
	client *laraveltest.Client
	n      int
}

func (c *rpc) call(method string, params any, header map[string]string) (*webtest.Response, map[string]any) {
	c.t.Helper()
	c.n++
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.n, "method": method, "params": params})
	if err != nil {
		c.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res := c.client.Do(req)
	if res.Status != http.StatusOK {
		return res, nil
	}
	if res.Header.Get("Mcp-Session-Id") != "" {
		c.t.Errorf("a stateless server set Mcp-Session-Id")
	}
	return res, decode(c.t, res)
}

func result(t *testing.T, msg map[string]any) map[string]any {
	t.Helper()
	r, ok := msg["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %v", msg)
	}
	return r
}

func TestA3MCPAnswersInitializeAndAToolCall(t *testing.T) {
	client := surfaces(t)
	c := &rpc{t: t, client: authed(client)}

	_, init := c.call("initialize", map[string]any{
		"protocolVersion": "2025-11-25", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "a3-test", "version": "1"},
	}, nil)
	ir := result(t, init)
	if ir["protocolVersion"] != "2025-11-25" || field[map[string]any](t, ir, "serverInfo")["name"] != "ergon" {
		t.Fatalf("initialize: %v", ir)
	}

	_, list := c.call("tools/list", map[string]any{}, map[string]string{"Mcp-Protocol-Version": "2025-11-25"})
	var names []string
	for _, tool := range field[[]any](t, result(t, list), "tools") {
		toolMap, ok := tool.(map[string]any)
		if !ok {
			t.Fatalf("tools/list: a tool is %T, not an object", tool)
		}
		names = append(names, field[string](t, toolMap, "name"))
	}
	if !slices.Contains(names, "probe_write") || slices.Contains(names, "probe_upload") || slices.Contains(names, "probe_download") {
		t.Errorf("tools/list: %v (the file pair is REST only, MCP-14)", names)
	}

	// A tool call in the legacy protocol: no session, no handshake state kept.
	_, wrote := c.call("tools/call", map[string]any{"name": "probe_write", "arguments": map[string]any{
		"label": "over mcp", "tags": []string{"a3"}, "payload": map[string]any{"n": 1}, "bytes": "AAH/",
	}}, map[string]string{"Mcp-Protocol-Version": "2025-11-25"})
	wr := result(t, wrote)
	if wr["isError"] == true {
		t.Fatalf("probe_write: %v", wr)
	}
	probe := field[map[string]any](t, wr, "structuredContent")
	id := field[string](t, probe, "id")
	client.AssertDatabaseHas("probes", db.Values{"id": id, "label": "over mcp"})

	// A tool call in the 2026-07-28 protocol: no initialize at all; version and capabilities in
	// _meta and mirrored in headers (MCP-02).
	_, read := c.call("tools/call", map[string]any{
		"name": "probe_read", "arguments": map[string]any{"id": id},
		"_meta": map[string]any{
			"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
			"io.modelcontextprotocol/clientCapabilities": map[string]any{},
			"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "a3-test", "version": "1"},
		},
	}, map[string]string{"Mcp-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": "probe_read"})
	rr := result(t, read)
	if got := field[map[string]any](t, rr, "structuredContent"); got["label"] != "over mcp" || got["bytes"] != "AAH/" {
		t.Errorf("probe_read: %v", rr)
	}

	// A refusal is a tool result with isError and the code (MCP-09), not a protocol error.
	_, refused := c.call("tools/call", map[string]any{"name": "probe_write", "arguments": map[string]any{"label": ""}},
		map[string]string{"Mcp-Protocol-Version": "2025-11-25"})
	fr := result(t, refused)
	if fr["isError"] != true || field[map[string]any](t, fr, "structuredContent")["code"] != "validation_failed" {
		t.Errorf("refusal: %v", fr)
	}
}

func TestMCPRefusesWhatTheTransportForbids(t *testing.T) {
	client := authed(surfaces(t))
	if res := client.Get("/mcp"); res.Status != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp: %d (stateless: POST only)", res.Status)
	}
	c := &rpc{t: t, client: client.WithHeader("Sec-Fetch-Site", "cross-site").WithHeader("Origin", "https://elsewhere.example")}
	if res, _ := c.call("tools/list", map[string]any{}, nil); res.Status != http.StatusForbidden {
		t.Errorf("a cross-origin browser request: %d, want 403", res.Status)
	}
}

// B3, sizes: with the framework's limits lifted on the two mounts, transport's own hold, and
// answer with the API's problem, not the framework's.
func TestB3TransportsLimitsHoldOnTheMounts(t *testing.T) {
	client := authed(surfaces(t))
	jsonOver := append([]byte(`{"label":"x","payload":"`), bytes.Repeat([]byte("a"), 2<<20)...)
	jsonOver = append(jsonOver, '"', '}')

	t.Run("JSON over 2 MiB, declared", func(t *testing.T) {
		p := wantProblem(t, client.PostBody("/api/v1/probes", "application/json", jsonOver), http.StatusRequestEntityTooLarge, "limit_exceeded")
		if p["limit"] != "body" || p["max"] != float64(2<<20) {
			t.Errorf("problem: %v", p)
		}
	})
	t.Run("JSON over 2 MiB, not declared", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/probes", io.MultiReader(bytes.NewReader(jsonOver)))
		req.Header.Set("Content-Type", "application/json")
		req.ContentLength = -1
		wantProblem(t, client.Do(req), http.StatusRequestEntityTooLarge, "limit_exceeded")
	})
	t.Run("MCP over 4 MiB", func(t *testing.T) {
		body := append([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"pad":"`), bytes.Repeat([]byte("a"), 4<<20)...)
		body = append(body, []byte(`"}}`)...)
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		wantProblem(t, client.Do(req), http.StatusRequestEntityTooLarge, "limit_exceeded")
	})

	fileLimitSubtests(t, client)
}

// fileLimitSubtests holds the 25 MB file limit on the upload route: refused over it, declared or
// not, and accepted at exactly the limit, in and out.
func fileLimitSubtests(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	probe := decode(t, client.PostJSON("/api/v1/probes", map[string]any{"label": "file holder"}))
	upload := "/api/v1/probes/" + field[string](t, probe, "id") + "/files/upload"
	t.Run("file over 25 MB, declared", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, upload, strings.NewReader("short"))
		req.ContentLength = 25_000_001
		p := wantProblem(t, client.Do(req), http.StatusRequestEntityTooLarge, "limit_exceeded")
		if p["limit"] != "file" || p["max"] != float64(25_000_000) {
			t.Errorf("problem: %v", p)
		}
	})
	t.Run("file over 25 MB, not declared", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, upload, io.LimitReader(pattern{}, 25_000_001))
		req.ContentLength = -1
		p := wantProblem(t, client.Do(req), http.StatusRequestEntityTooLarge, "limit_exceeded")
		if p["limit"] != "file" {
			t.Errorf("problem: %v", p)
		}
	})
	t.Run("file of exactly 25 MB in and out", func(t *testing.T) {
		sum := sha256.New()
		body := io.TeeReader(io.LimitReader(pattern{}, 25_000_000), sum)
		req := httptest.NewRequest(http.MethodPost, upload, body)
		req.ContentLength = 25_000_000
		res := client.Do(req)
		if res.Status != http.StatusCreated {
			t.Fatalf("upload: %d %.300s", res.Status, res.Body)
		}
		f := decode(t, res)
		want := hex.EncodeToString(sum.Sum(nil))
		if f["size"] != float64(25_000_000) || f["sha256"] != want {
			t.Fatalf("uploaded file: %v, want sha256 %s", f, want)
		}
		dl := client.Get(res.Header.Get("Location"))
		got := sha256.Sum256([]byte(dl.Body))
		if dl.Status != http.StatusOK || hex.EncodeToString(got[:]) != want || dl.Header.Get("Content-Length") != strconv.Itoa(25_000_000) ||
			dl.Header.Get("ETag") != fmt.Sprintf("%q", want) {
			t.Errorf("download: %d, %d bytes, headers %v", dl.Status, len(dl.Body), dl.Header)
		}
	})
}

// pattern is an endless body of bytes that do not repeat at a power-of-two period.
type pattern struct{}

func (p pattern) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = byte(((i*31 + i/253) ^ 0x5a) & 0xff)
	}
	return len(b), nil
}
