package rest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// api is the API as one caller: h puts the caller's token on every request.
type api struct {
	t *testing.T
	h http.Handler
}

// newAPI is the API on a fresh core as agent-0.
func newAPI(t *testing.T, change ...func(*ops.Ports)) api {
	return asAgent(t, harness.NewCore(t, change...))
}

func asAgent(t *testing.T, h harness.Core) api { return as(t, h, h, harness.CountingID(900)) }

// as is h's API as actor, whose token by checks: h itself, or another core where h's own check would
// refuse or fail before the call under test.
func as(t *testing.T, h, by harness.Core, actor uuid.UUID) api {
	t.Helper()
	harness.SignIn(t, h, actor)
	return withToken(t, rest.New(h.Core, transport.Config{Verify: by.Authenticate}), harness.SignIn(t, by, actor))
}

func withToken(t *testing.T, srv http.Handler, token string) api {
	return api{t: t, h: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		srv.ServeHTTP(w, r)
	})}
}

// reply is a response read whole: the recorder's body is in memory, so there is nothing to close.
type reply struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// replyOf reads the recorded response whole and closes its body.
func replyOf(t *testing.T, rec *httptest.ResponseRecorder) *reply {
	t.Helper()
	res := rec.Result()
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return &reply{StatusCode: res.StatusCode, Header: res.Header, Body: b}
}

func (a api) do(method, path, contentType string, body io.Reader) *reply {
	a.t.Helper()
	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	keyWrite(req)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return replyOf(a.t, rec)
}

// keyWrite gives a write with no Idempotency-Key a fresh one, as a client does for each new call
// (IK-1); a test of the key itself sets its own.
func keyWrite(req *http.Request) {
	if req.Method != http.MethodGet && req.Header.Get(transport.IdempotencyKeyHeader) == "" {
		req.Header.Set(transport.IdempotencyKeyHeader, uuid.NewString())
	}
}

func decode(t *testing.T, res *reply) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.NewDecoder(bytes.NewReader(res.Body)).Decode(&out); err != nil {
		t.Fatalf("not JSON (%d): %v", res.StatusCode, err)
	}
	return out
}

func wantProblem(t *testing.T, res *reply, status int, code string) map[string]any {
	t.Helper()
	if res.StatusCode != status || res.Header.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("want a %d problem, got %d %s", status, res.StatusCode, res.Header.Get("Content-Type"))
	}
	p := decode(t, res)
	if p["code"] != code || p["type"] != "urn:ergon:problem:"+code || p["title"] == "" || p["request_id"] != res.Header.Get("X-Request-Id") {
		t.Errorf("problem: %v", p)
	}
	return p
}

func TestEveryCatalogueOperationOnTheAPIHasOneRoute(t *testing.T) {
	routes := map[string]int{}
	for _, r := range rest.Routes() {
		routes[r.Op]++
	}
	for _, e := range ops.Catalogue() {
		offered := slices.Contains(e.Surfaces, domain.SurfaceAPI)
		if offered && routes[e.Name] != 1 || !offered && routes[e.Name] != 0 {
			t.Errorf("%s: offered on api %v, %d routes (PL-6)", e.Name, offered, routes[e.Name])
		}
		delete(routes, e.Name)
	}
	for op := range routes {
		t.Errorf("route for %s, which is not in the catalogue", op)
	}
}

func TestProblems(t *testing.T) {
	a := newAPI(t)
	cases := []struct {
		name, method, path, contentType, body string
		status                                int
		code                                  string
	}{
		{"not JSON", "POST", "/api/v1/tasks", "text/plain", "{}", 415, "unsupported_media_type"},
		{"bad JSON", "POST", "/api/v1/tasks", "application/json", "{", 400, "invalid_parameter"},
		{"invalid", "POST", "/api/v1/tasks", "application/json", `{"title":""}`, 422, "validation_failed"},
		{"missing task", "GET", "/api/v1/tasks/" + uuid.Must(uuid.NewV7()).String(), "", "", 404, "not_found"},
		{"unknown path", "GET", "/api/v1/nothing", "", "", 404, "not_found"},
		{"prefix alone", "GET", "/api/v1", "", "", 404, "not_found"},
		{"unclean path", "GET", "/api/v1/tasks/../tasks", "", "", 404, "not_found"},
		{"wrong method", "DELETE", "/api/v1/tasks", "", "", 405, "method_not_allowed"},
		{"unknown list argument", "GET", "/api/v1/tasks?eligible=true", "", "", 400, "invalid_parameter"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := a.do(c.method, c.path, c.contentType, strings.NewReader(c.body))
			p := wantProblem(t, res, c.status, c.code)
			if c.code == "validation_failed" {
				if errs, _ := p["errors"].([]any); len(errs) != 1 || fieldOf(errs[0]) != "title" {
					t.Errorf("errors: %v", p["errors"])
				}
			}
			if c.status == 405 && res.Header.Get("Allow") != "GET, HEAD, POST" {
				t.Errorf("Allow %q", res.Header.Get("Allow"))
			}
		})
	}
}

// fieldOf is the "field" member of one entry of a problem's errors list.
func fieldOf(entry any) any {
	m, _ := entry.(map[string]any)
	return m["field"]
}

type brokenTasks struct{ ops.TaskStore }

func (brokenTasks) Task(context.Context, uuid.UUID) (domain.Task, error) {
	return domain.Task{}, errors.New("the disk is on fire at /var/lib/secret")
}

func TestAnInternalErrorShowsOnlyTheRequestID(t *testing.T) {
	a := newAPI(t, func(p *ops.Ports) { p.Tasks = brokenTasks{p.Tasks} })
	res := a.do(http.MethodGet, "/api/v1/tasks/"+harness.CountingID(1).String(), "", nil)
	body := res.Body
	if res.StatusCode != http.StatusInternalServerError || bytes.Contains(body, []byte("fire")) || !bytes.Contains(body, []byte(`"code":"internal"`)) {
		t.Errorf("%d %s", res.StatusCode, body)
	}
}

type slowTasks struct{ ops.TaskStore }

func (slowTasks) Task(ctx context.Context, _ uuid.UUID) (domain.Task, error) {
	<-ctx.Done()
	return domain.Task{}, ctx.Err()
}

func TestADeadlinePassedIsUnavailable(t *testing.T) {
	a := newAPI(t, func(p *ops.Ports) { p.Tasks = slowTasks{p.Tasks} })
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/"+harness.CountingID(1).String(), nil)
	ctx, cancel := context.WithTimeout(req.Context(), 0)
	defer cancel()
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req.WithContext(ctx))
	res := replyOf(t, rec)
	wantProblem(t, res, http.StatusServiceUnavailable, "unavailable")
	if res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
}
