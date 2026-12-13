package feature_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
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

// ownerTokens holds the owner's token of each test application, made once by the bootstrap
// command: the environment's token only reads now (P2-h).
var ownerTokens sync.Map

// authed is client with the owner's token.
func authed(client *laraveltest.Client) *laraveltest.Client {
	token, ok := ownerTokens.Load(client)
	if !ok {
		token = strings.TrimSpace(client.Command("credential:owner-token").AssertSuccessful().Stdout)
		ownerTokens.Store(client, token)
	}
	secret, _ := token.(string)
	return client.WithHeader("Authorization", "Bearer "+secret)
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

// keyed is client with a fresh Idempotency-Key, as a client sends for each new write (IK-1).
func keyed(client *laraveltest.Client) *laraveltest.Client {
	return client.WithHeader("Idempotency-Key", freshKey())
}

// freshKey is a new idempotency key, unlike any other.
func freshKey() string { return "feature-" + rand.Text() }

func TestB1RESTReachesTheCoreBuiltAtStart(t *testing.T) {
	client := surfaces(t)
	res := keyed(authed(client)).PostJSON("/api/v1/tasks", map[string]any{
		"title": "through the mount", "tags": []string{"b1"}, "custom": map[string]any{"k": 1},
		"effort": 2, "due_at": "2026-12-12T01:02:03.456789Z",
	})
	if res.Status != http.StatusCreated {
		t.Fatalf("POST /api/v1/tasks: %d %s", res.Status, res.Body)
	}
	p := decode(t, res)
	id, _ := p["id"].(string)
	if res.Header.Get("Location") != "/api/v1/tasks/"+id {
		t.Errorf("Location: %q", res.Header.Get("Location"))
	}
	client.AssertDatabaseHas("tasks", db.Values{"id": id, "title": "through the mount"})

	got := decode(t, authed(client).GetJSON("/api/v1/tasks/"+id).AssertOK())
	if got["title"] != "through the mount" || got["effort"] != float64(2) || got["due_at"] != "2026-12-12T01:02:03.456789Z" {
		t.Errorf("read back %v", got)
	}
}

func TestTheBearerCheckGuardsBothMounts(t *testing.T) {
	client := surfaces(t)
	for _, path := range []string{"/api/v1/tasks", "/api/v1/nothing", "/mcp"} {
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
}

// With no environment token configured, that value is refused like any unknown token.
func TestNoConfiguredTokenRefusesEveryRequest(t *testing.T) {
	client := tests.New(t).WithHeader("Authorization", "Bearer "+probeToken)
	wantProblem(t, client.PostJSON("/api/v1/tasks", map[string]any{"title": "x"}), http.StatusUnauthorized, "unauthenticated")
}

// P2-h: the environment's token speaks as the smoke actor, which reads and never writes.
func TestTheEnvironmentTokenOnlyReads(t *testing.T) {
	client := surfaces(t).WithHeader("Authorization", "Bearer "+probeToken)
	me := decode(t, client.GetJSON("/api/v1/actors/me").AssertOK())
	if actor, _ := me["actor"].(map[string]any); actor["handle"] != "smoke" {
		t.Errorf("the environment's token speaks as %v", me["actor"])
	}
	wantProblem(t, keyed(client).PostJSON("/api/v1/tasks", map[string]any{"title": "x"}), http.StatusForbidden, "forbidden")
	wantProblem(t, client.PostJSON("/api/v1/tasks", map[string]any{"title": "x"}), http.StatusBadRequest, "idempotency_key_required")
}

func TestRESTAnswersItsOwnProblemsForUnknownRoutes(t *testing.T) {
	client := authed(surfaces(t))
	wantProblem(t, client.GetJSON("/api/v1/nothing/here"), http.StatusNotFound, "not_found")
	wantProblem(t, client.GetJSON("/api/v1/"), http.StatusNotFound, "not_found")
	res := client.DeleteJSON("/api/v1/tasks")
	wantProblem(t, res, http.StatusMethodNotAllowed, "method_not_allowed")
	if res.Header.Get("Allow") != "GET, HEAD, POST" {
		t.Errorf("Allow: %q", res.Header.Get("Allow"))
	}
	wantProblem(t, keyed(client).PostBody("/api/v1/tasks", "text/plain", []byte("title")), http.StatusUnsupportedMediaType, "unsupported_media_type")
	p := wantProblem(t, keyed(client).PostJSON("/api/v1/tasks", map[string]any{"title": ""}), http.StatusUnprocessableEntity, "validation_failed")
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
	if !slices.Contains(names, "task_create") || slices.Contains(names, "task_count") {
		t.Errorf("tools/list: %v (task.count is ui and system only)", names)
	}

	// A tool call in the legacy protocol: no session, no handshake state kept.
	_, wrote := c.call("tools/call", map[string]any{"name": "task_create", "arguments": map[string]any{
		"title": "over mcp", "tags": []string{"a3"}, "custom": map[string]any{"n": 1}, "effort": 1,
		"idempotency_key": freshKey(),
	}}, map[string]string{"Mcp-Protocol-Version": "2025-11-25"})
	wr := result(t, wrote)
	if wr["isError"] == true {
		t.Fatalf("task_create: %v", wr)
	}
	ref := field[map[string]any](t, field[map[string]any](t, wr, "structuredContent"), "task")
	id := field[string](t, ref, "id")
	client.AssertDatabaseHas("tasks", db.Values{"id": id, "title": "over mcp"})

	// A tool call in the 2026-07-28 protocol: no initialize at all; version and capabilities in
	// _meta and mirrored in headers (MCP-02).
	_, read := c.call("tools/call", map[string]any{
		"name": "task_get", "arguments": map[string]any{"task": id},
		"_meta": map[string]any{
			"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
			"io.modelcontextprotocol/clientCapabilities": map[string]any{},
			"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "a3-test", "version": "1"},
		},
	}, map[string]string{"Mcp-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": "task_get"})
	rr := result(t, read)
	if got := field[map[string]any](t, rr, "structuredContent"); got["title"] != "over mcp" || got["effort"] != float64(1) {
		t.Errorf("task_get: %v", rr)
	}

	// A refusal is a tool result with isError and the code (MCP-09), not a protocol error.
	_, refused := c.call("tools/call", map[string]any{"name": "task_create", "arguments": map[string]any{"title": ""}},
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
	jsonOver := append([]byte(`{"title":"x","description":"`), bytes.Repeat([]byte("a"), 2<<20)...)
	jsonOver = append(jsonOver, '"', '}')

	t.Run("JSON over 2 MiB, declared", func(t *testing.T) {
		p := wantProblem(t, keyed(client).PostBody("/api/v1/tasks", "application/json", jsonOver), http.StatusRequestEntityTooLarge, "limit_exceeded")
		if p["limit"] != "body" || p["max"] != float64(2<<20) {
			t.Errorf("problem: %v", p)
		}
	})
	t.Run("JSON over 2 MiB, not declared", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", io.MultiReader(bytes.NewReader(jsonOver)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", freshKey())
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
}
