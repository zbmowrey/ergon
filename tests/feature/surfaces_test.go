package feature_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// Risk checks B1, B2 and B3 and A3 (in process) of docs/01-architecture.md section 13 (task
// W1-08): the REST and MCP handlers mounted on bare routes, through the framework's test client.

const probeToken = "test-probe-token"

func surfaces(t *testing.T) *laraveltest.Client {
	t.Helper()
	return tests.New(t, laraveltest.Env(map[string]string{services.ProbeTokenEnv: probeToken}))
}

// seen is what the echo handler saw of one request.
type seen struct {
	Method, Path, EscapedPath, RawQuery, ContentType string
	Body                                             []byte
}

// echo stands in for the REST handler: it records each request and answers with a status,
// headers and body of its own, so a test can see what reached it and what came back.
type echo struct {
	mu   sync.Mutex
	seen []seen
}

func (e *echo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	e.mu.Lock()
	e.seen = append(e.seen, seen{r.Method, r.URL.Path, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Content-Type"), body})
	e.mu.Unlock()
	status := http.StatusTeapot
	if s := r.URL.Query().Get("status"); s == "500" {
		status = http.StatusInternalServerError
	} else if s == "404" {
		status = http.StatusNotFound
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Echo", "plain handler")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"echo":true}`)
}

func (e *echo) last(t *testing.T) seen {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.seen) == 0 {
		t.Fatal("the request never reached the plain handler")
	}
	return e.seen[len(e.seen)-1]
}

// TestB2OneWildcardRoutePassesEveryRequestUntouched: every method and path under /api/v1 reaches
// the plain handler as sent (method, path, query, body), and its answer comes back as written.
func TestB2OneWildcardRoutePassesEveryRequestUntouched(t *testing.T) {
	client := surfaces(t)
	plain := &echo{}
	services.From(client.Context()).REST = plain

	manyFields := strings.Repeat("a=1&", 1500) + "b=2"
	big := bytes.Repeat([]byte("x"), 3<<20) // over the framework's 2 MiB body default
	cases := []passCase{
		{name: "GET", method: "GET", target: "/api/v1/probes"},
		{name: "HEAD", method: "HEAD", target: "/api/v1/probes/1"},
		{name: "POST JSON", method: "POST", target: "/api/v1/probes", contentType: "application/json", body: []byte(`{"label":" padded ","x":""}`)},
		{name: "PUT", method: "PUT", target: "/api/v1/x", body: []byte("put")},
		{name: "PATCH", method: "PATCH", target: "/api/v1/x", body: []byte("patch")},
		{name: "DELETE", method: "DELETE", target: "/api/v1/x"},
		{name: "OPTIONS", method: "OPTIONS", target: "/api/v1/x"},
		{
			name: "CORS preflight", method: "OPTIONS", target: "/api/v1/probes",
			header: map[string]string{"Origin": "https://elsewhere.example", "Access-Control-Request-Method": "POST"},
		},
		{name: "cross-origin GET", method: "GET", target: "/api/v1/probes", header: map[string]string{"Origin": "https://elsewhere.example"}},
		{name: "method override header", method: "POST", target: "/api/v1/x", header: map[string]string{"X-HTTP-Method-Override": "DELETE"}},
		{name: "method override query", method: "POST", target: "/api/v1/x?_method=PATCH", wantQ: "_method=PATCH"},
		{name: "method override form", method: "POST", target: "/api/v1/x", contentType: "application/x-www-form-urlencoded", body: []byte("_method=PUT&a=+b+")},
		// The kernel trims a trailing slash before routing, for every route (decision W1-08b):
		// the API has no path that ends in a slash, so the handler sees the same resource.
		{name: "trailing slash", method: "GET", target: "/api/v1/probes/", wantEscaped: "/api/v1/probes"},
		{name: "root of the prefix", method: "GET", target: "/api/v1/", wantEscaped: "/api/v1"},
		{name: "prefix alone", method: "GET", target: "/api/v1"},
		{name: "escaped slash", method: "GET", target: "/api/v1/a%2Fb", wantEscaped: "/api/v1/a%2Fb"},
		{name: "many query fields", method: "GET", target: "/api/v1/x?" + manyFields, wantQ: manyFields},
		{name: "body over 2 MiB", method: "POST", target: "/api/v1/x", contentType: "application/json", body: big},
		{name: "handler's 500", method: "GET", target: "/api/v1/x?status=500", wantQ: "status=500", wantStatus: 500},
		{name: "handler's 404", method: "GET", target: "/api/v1/nothing?status=404", wantQ: "status=404", wantStatus: 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { checkPassedUntouched(t, client, plain, c) })
	}
}

// passCase is one request sent through the /api/v1 wildcard, with what the plain handler must
// see and answer.
type passCase struct {
	name, method, target, contentType string
	header                            map[string]string
	body                              []byte
	wantEscaped, wantQ                string
	wantStatus                        int
}

// checkPassedUntouched sends c through client and checks what the plain handler saw and what
// came back.
func checkPassedUntouched(t *testing.T, client *laraveltest.Client, plain *echo, c passCase) {
	t.Helper()
	req := httptest.NewRequest(c.method, c.target, bytes.NewReader(c.body))
	if c.contentType != "" {
		req.Header.Set("Content-Type", c.contentType)
	}
	for k, v := range c.header {
		req.Header.Set(k, v)
	}
	res := client.WithoutRedirects().Do(req)

	got := plain.last(t)
	wantMethod := c.method
	if got.Method != wantMethod {
		t.Errorf("method: the handler saw %s, sent %s", got.Method, wantMethod)
	}
	wantEscaped := c.wantEscaped
	if wantEscaped == "" {
		wantEscaped = strings.SplitN(c.target, "?", 2)[0]
	}
	if got.EscapedPath != wantEscaped {
		t.Errorf("path: the handler saw %q, sent %q", got.EscapedPath, wantEscaped)
	}
	if got.RawQuery != c.wantQ {
		t.Errorf("query: the handler saw %d bytes %.40q, sent %d bytes", len(got.RawQuery), got.RawQuery, len(c.wantQ))
	}
	if !bytes.Equal(got.Body, c.body) && (len(got.Body) != 0 || len(c.body) != 0) {
		t.Errorf("body: the handler saw %d bytes, sent %d", len(got.Body), len(c.body))
	}
	checkAnswer(t, res, c)
}

// checkAnswer checks that the plain handler's status, headers and body came back as written.
func checkAnswer(t *testing.T, res *webtest.Response, c passCase) {
	t.Helper()
	wantStatus := c.wantStatus
	if wantStatus == 0 {
		wantStatus = http.StatusTeapot
	}
	if res.Status != wantStatus {
		t.Errorf("status: got %d, the handler answered %d", res.Status, wantStatus)
	}
	if res.Header.Get("X-Echo") != "plain handler" || res.Header.Get("Content-Type") != "application/problem+json" {
		t.Errorf("headers: the handler's were not kept: %v", res.Header)
	}
	if c.method != "HEAD" && res.Body != `{"echo":true}` {
		t.Errorf("body: got %.80q, the handler wrote {\"echo\":true}", res.Body)
	}
	if v := res.Header.Get("Access-Control-Allow-Origin"); v != "" {
		t.Errorf("CORS: the framework opened the API to other origins (Access-Control-Allow-Origin: %s)", v)
	}
}
