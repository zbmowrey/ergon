package rest_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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

var cfg = transport.Config{Token: "t", Actor: harness.CountingID(900)}

type api struct {
	t *testing.T
	h http.Handler
}

func newAPI(t *testing.T, change ...func(*ops.Ports)) api {
	return api{t: t, h: rest.New(harness.NewCore(t, change...).Core, cfg)}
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
	req.Header.Set("Authorization", "Bearer t")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return replyOf(a.t, rec)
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

func TestProbeWriteAndRead(t *testing.T) {
	a := newAPI(t)
	res := a.do(http.MethodPost, "/api/v1/probes", "application/json; charset=utf-8",
		strings.NewReader(`{"label":"one","tags":["a"],"payload":{"k":[1]},"bytes":"AAH/","seen_at":"2026-12-12T01:02:03.4567891+01:00"}`))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("write: %d %v", res.StatusCode, decode(t, res))
	}
	p := decode(t, res)
	want := map[string]any{
		"id": harness.CountingID(1).String(), "label": "one", "tags": []any{"a"}, "payload": map[string]any{"k": []any{float64(1)}},
		"bytes": "AAH/", "created_at": "2026-12-12T09:00:00.000000Z", "seen_at": "2026-12-12T00:02:03.456789Z",
	}
	for k, v := range want {
		got, err := json.Marshal(p[k])
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(must(json.Marshal(v))) {
			t.Errorf("%s: got %s, want %v", k, got, v)
		}
	}
	if res.Header.Get("Location") != "/api/v1/probes/"+harness.CountingID(1).String() {
		t.Errorf("Location %q", res.Header.Get("Location"))
	}
	read := a.do(http.MethodGet, "/api/v1/probes/"+harness.CountingID(1).String(), "", nil)
	if read.StatusCode != http.StatusOK {
		t.Fatalf("read: %d", read.StatusCode)
	}
	if got := decode(t, read); got["label"] != "one" || got["seen_at"] != "2026-12-12T00:02:03.456789Z" {
		t.Errorf("read: %v", got)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func TestNullsAreSent(t *testing.T) {
	a := newAPI(t)
	p := decode(t, a.do(http.MethodPost, "/api/v1/probes", "application/json", strings.NewReader(`{"label":"bare"}`)))
	if v, ok := p["seen_at"]; !ok || v != nil {
		t.Errorf("seen_at: %v present %v (04#2: nulls are sent)", v, ok)
	}
	if tags, _ := p["tags"].([]any); tags == nil || len(tags) != 0 {
		t.Errorf("tags: %v", p["tags"])
	}
}

func TestProblems(t *testing.T) {
	a := newAPI(t)
	cases := []struct {
		name, method, path, contentType, body string
		status                                int
		code                                  string
	}{
		{"not JSON", "POST", "/api/v1/probes", "text/plain", "{}", 415, "unsupported_media_type"},
		{"bad JSON", "POST", "/api/v1/probes", "application/json", "{", 400, "invalid_parameter"},
		{"unknown field", "POST", "/api/v1/probes", "application/json", `{"label":"x","nope":1}`, 400, "invalid_parameter"},
		{"invalid", "POST", "/api/v1/probes", "application/json", `{"label":""}`, 422, "validation_failed"},
		{"id not a uuid", "GET", "/api/v1/probes/ERG-1", "", "", 404, "not_found"},
		{"missing probe", "GET", "/api/v1/probes/" + uuid.Must(uuid.NewV7()).String(), "", "", 404, "not_found"},
		{"missing file", "GET", "/api/v1/probe-files/" + uuid.Must(uuid.NewV7()).String() + "/content", "", "", 404, "not_found"},
		{"upload onto a missing probe", "POST", "/api/v1/probes/" + uuid.Must(uuid.NewV7()).String() + "/files/upload", "", "x", 404, "not_found"},
		{"unknown path", "GET", "/api/v1/nothing", "", "", 404, "not_found"},
		{"prefix alone", "GET", "/api/v1", "", "", 404, "not_found"},
		{"unclean path", "GET", "/api/v1/probes/../probes", "", "", 404, "not_found"},
		{"wrong method", "DELETE", "/api/v1/probes", "", "", 405, "method_not_allowed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := a.do(c.method, c.path, c.contentType, strings.NewReader(c.body))
			p := wantProblem(t, res, c.status, c.code)
			if c.code == "validation_failed" {
				if errs, _ := p["errors"].([]any); len(errs) != 1 || fieldOf(errs[0]) != "label" {
					t.Errorf("errors: %v", p["errors"])
				}
			}
			if c.status == 405 && res.Header.Get("Allow") != "POST" {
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

type brokenProbes struct{ ops.ProbeStore }

func (brokenProbes) Probe(context.Context, uuid.UUID) (domain.Probe, error) {
	return domain.Probe{}, errors.New("the disk is on fire at /var/lib/secret")
}

func TestAnInternalErrorShowsOnlyTheRequestID(t *testing.T) {
	a := newAPI(t, func(p *ops.Ports) { p.Probes = brokenProbes{p.Probes} })
	res := a.do(http.MethodGet, "/api/v1/probes/"+harness.CountingID(1).String(), "", nil)
	body := res.Body
	if res.StatusCode != http.StatusInternalServerError || bytes.Contains(body, []byte("fire")) || !bytes.Contains(body, []byte(`"code":"internal"`)) {
		t.Errorf("%d %s", res.StatusCode, body)
	}
}

type slowProbes struct{ ops.ProbeStore }

func (slowProbes) Probe(ctx context.Context, _ uuid.UUID) (domain.Probe, error) {
	<-ctx.Done()
	return domain.Probe{}, ctx.Err()
}

func TestADeadlinePassedIsUnavailable(t *testing.T) {
	a := newAPI(t, func(p *ops.Ports) { p.Probes = slowProbes{p.Probes} })
	req := httptest.NewRequest(http.MethodGet, "/api/v1/probes/"+harness.CountingID(1).String(), nil)
	req.Header.Set("Authorization", "Bearer t")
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

func TestUploadAndDownload(t *testing.T) {
	a := newAPI(t)
	probe := decode(t, a.do(http.MethodPost, "/api/v1/probes", "application/json", strings.NewReader(`{"label":"f"}`)))
	body := bytes.Repeat([]byte("plain text\n"), 1000)
	probeID, _ := probe["id"].(string)
	res := a.do(http.MethodPost, "/api/v1/probes/"+probeID+"/files/upload", "image/png", bytes.NewReader(body))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("upload: %d %v", res.StatusCode, decode(t, res))
	}
	f := decode(t, res)
	sum := sha256.Sum256(body)
	if f["size"] != float64(len(body)) || f["sha256"] != hex.EncodeToString(sum[:]) || f["media_type"] != "text/plain; charset=utf-8" {
		t.Errorf("file %v (the type is detected, not taken from Content-Type)", f)
	}
	dl := a.do(http.MethodGet, res.Header.Get("Location"), "", nil)
	got := dl.Body
	if dl.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
		t.Fatalf("download: %d, %d bytes", dl.StatusCode, len(got))
	}
	for k, v := range map[string]string{
		"Content-Type": "text/plain; charset=utf-8", "Content-Length": "11000", "ETag": `"` + hex.EncodeToString(sum[:]) + `"`,
		"X-Content-Type-Options": "nosniff", "Content-Security-Policy": "sandbox", "Content-Disposition": "attachment",
		"Cache-Control": "private, max-age=31536000, immutable",
	} {
		if dl.Header.Get(k) != v {
			t.Errorf("%s: %q, want %q", k, dl.Header.Get(k), v)
		}
	}
	head := a.do(http.MethodHead, res.Header.Get("Location"), "", nil)
	if n := len(head.Body); head.StatusCode != http.StatusMethodNotAllowed && n != 0 {
		t.Errorf("HEAD: %d with %d bytes", head.StatusCode, n)
	}
}

func TestUploadOverTheLimitIsRefusedWith413(t *testing.T) {
	a := newAPI(t)
	probe := decode(t, a.do(http.MethodPost, "/api/v1/probes", "application/json", strings.NewReader(`{"label":"f"}`)))
	probeID, _ := probe["id"].(string)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/probes/"+probeID+"/files/upload",
		io.LimitReader(zeros{}, domain.FileMax+1))
	req.ContentLength = -1
	req.Header.Set("Authorization", "Bearer t")
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	p := wantProblem(t, replyOf(t, rec), http.StatusRequestEntityTooLarge, "limit_exceeded")
	if p["limit"] != "file" || p["max"] != float64(domain.FileMax) {
		t.Errorf("problem %v", p)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
