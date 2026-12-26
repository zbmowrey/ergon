package transport_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

var (
	agent = uuid.MustParse("00000000-0000-7000-8000-0000000000aa")
	cfg   = transport.Config{Verify: verify}
)

// verify is a verifier that knows two secrets, and fails on a third.
func verify(_ context.Context, secret string) (domain.Identity, error) {
	switch secret {
	case "the-token":
		return domain.Identity{Actor: agent}, nil
	case "good":
		return domain.Identity{Actor: agent, Credential: agent, Scopes: []domain.Capability{domain.CapRead}}, nil
	case "broken":
		return domain.Identity{}, errors.New("the store is down")
	}
	return domain.Identity{}, &domain.NotAuthenticatedError{Detail: "The bearer token was revoked."}
}

// caught records the caller record a guarded handler was given.
type caught struct {
	called bool
	caller domain.Caller
}

func (c *caught) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.called = true
	c.caller = transport.Caller(r, domain.SurfaceAPI)
	w.WriteHeader(http.StatusNoContent)
}

func problem(t *testing.T, res *http.Response) map[string]any {
	t.Helper()
	if ct := res.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type %q", ct)
	}
	var p map[string]any
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGuardRefusesEveryBadAuthorizationTheSameWay(t *testing.T) {
	for _, header := range []string{"", "Bearer", "Bearer ", "Bearer wrong", "Basic the-token", "the-token", "Bearer the-token2", "Bearer the-toke"} {
		next := &caught{}
		h := transport.RequestID(transport.Guard(cfg)(next))
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		res := rec.Result()
		if res.StatusCode != http.StatusUnauthorized || next.called {
			t.Errorf("%q: status %d, handler called %v", header, res.StatusCode, next.called)
			continue
		}
		if res.Header.Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("%q: WWW-Authenticate %q", header, res.Header.Get("WWW-Authenticate"))
		}
		p := problem(t, res)
		if p["code"] != "unauthenticated" || p["status"] != float64(401) || p["request_id"] != res.Header.Get("X-Request-Id") {
			t.Errorf("%q: problem %v", header, p)
		}
	}
}

func TestGuardLetsTheTokenThroughAsTheActor(t *testing.T) {
	for _, header := range []string{"Bearer the-token", "bearer the-token", "BEARER  the-token "} {
		next := &caught{}
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("Authorization", header)
		req.Header.Set("Idempotency-Key", "k-1")
		req.Header.Set(transport.SessionRefHeader, "s-1")
		req.Header.Set(transport.WorkerLabelHeader, "alpha")
		rec := httptest.NewRecorder()
		transport.RequestID(transport.Guard(cfg)(next)).ServeHTTP(rec, req)
		if !next.called {
			t.Fatalf("%q: refused (%d)", header, rec.Code)
		}
		want := domain.Caller{
			ActorID: agent, Surface: domain.SurfaceAPI, RequestID: rec.Header().Get("X-Request-Id"), IdempotencyKey: "k-1",
			SessionRef: "s-1", WorkerLabel: "alpha",
		}
		if !reflect.DeepEqual(next.caller, want) || want.RequestID == "" {
			t.Errorf("%q: caller %+v, want %+v", header, next.caller, want)
		}
	}
}

func TestGuardWithNoVerifierRefusesEverything(t *testing.T) {
	next := &caught{}
	for _, header := range []string{"Bearer ", "Bearer x"} {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("Authorization", header)
		rec := httptest.NewRecorder()
		transport.Guard(transport.Config{})(next).ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || next.called {
			t.Errorf("%q: %d", header, rec.Code)
		}
	}
}

func TestCallerWithoutTheGuardHasNoActor(t *testing.T) {
	c := transport.Caller(httptest.NewRequest(http.MethodGet, "/x", nil), domain.SurfaceMCP)
	if c.ActorID != uuid.Nil || c.Surface != domain.SurfaceMCP {
		t.Errorf("caller %+v", c)
	}
}

func TestRequestIDIsNewForEveryRequestAndNotTheCallers(t *testing.T) {
	seen := map[string]bool{}
	h := transport.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if transport.RequestIDFrom(r.Context()) != w.Header().Get("X-Request-Id") {
			t.Error("the context's id differs from the header's")
		}
	}))
	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-Request-Id", "chosen-by-the-caller")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		id := rec.Header().Get("X-Request-Id")
		if id == "" || id == "chosen-by-the-caller" || seen[id] {
			t.Errorf("request id %q", id)
		}
		seen[id] = true
	}
}

var small = transport.Limit{Name: "body", Body: 10, Timeout: time.Second}

func TestLimitedRefusesADeclaredLengthBeforeReading(t *testing.T) {
	next := &caught{}
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(strings.Repeat("a", 11)))
	rec := httptest.NewRecorder()
	transport.Limited(small, next).ServeHTTP(rec, req)
	res := rec.Result()
	if res.StatusCode != http.StatusRequestEntityTooLarge || next.called {
		t.Fatalf("status %d, handler called %v", res.StatusCode, next.called)
	}
	if p := problem(t, res); p["code"] != "limit_exceeded" || p["limit"] != "body" || p["max"] != float64(10) {
		t.Errorf("problem %v", p)
	}
}

func TestLimitedStopsABodyThatRunsPastTheLimit(t *testing.T) {
	var read []byte
	var err error
	h := transport.Limited(small, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		read, err = io.ReadAll(r.Body)
	}))
	req := httptest.NewRequest(http.MethodPost, "/x", io.MultiReader(strings.NewReader(strings.Repeat("a", 50))))
	req.ContentLength = -1
	h.ServeHTTP(httptest.NewRecorder(), req)
	if !transport.TooLarge(err) || len(read) != 10 {
		t.Errorf("read %d bytes, err %v (TooLarge %v)", len(read), err, transport.TooLarge(err))
	}
	if transport.TooLarge(errors.New("other")) {
		t.Error("TooLarge of an unrelated error")
	}
}

func TestLimitedPassesABodyAtTheLimitAndSetsTheDeadline(t *testing.T) {
	var read string
	var deadline time.Time
	h := transport.Limited(small, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		read = string(b)
		deadline, _ = r.Context().Deadline()
	}))
	// ast-grep-ignore: pl2-clock-port -- the deadline under test is wall time, set from the system clock by Limited
	start := time.Now()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("0123456789")))
	if read != "0123456789" {
		t.Errorf("read %q", read)
	}
	if deadline.IsZero() || deadline.Before(start) || deadline.After(start.Add(small.Timeout+time.Second)) {
		t.Errorf("deadline %v, want about %v after %v", deadline, small.Timeout, start)
	}
}

func TestLimitedEndsTheContextAtTheTimeout(t *testing.T) {
	var err error
	h := transport.Limited(transport.Limit{Body: 1, Timeout: 10 * time.Millisecond}, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		err = r.Context().Err()
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("context ended with %v", err)
	}
}

func TestTheLimitsAreTheDocumentedOnes(t *testing.T) {
	for _, c := range []struct {
		l       transport.Limit
		body    int64
		timeout time.Duration
	}{
		{transport.LimitJSON, 2 << 20, 30 * time.Second},
		{transport.LimitBatch, 8 << 20, 30 * time.Second},
		{transport.LimitUpload, 25_000_000, 120 * time.Second},
		{transport.LimitMCP, 4 << 20, 10 * time.Second},
	} {
		if c.l.Body != c.body || c.l.Timeout != c.timeout {
			t.Errorf("%+v: want %d bytes, %v (04#11, 05#3)", c.l, c.body, c.timeout)
		}
	}
}

func TestReadDeadlineEndsASlowBodyOnARealConnection(t *testing.T) {
	var err error
	done := make(chan struct{})
	srv := httptest.NewServer(transport.Limited(transport.Limit{Body: 1 << 20, Timeout: 100 * time.Millisecond},
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, err = io.ReadAll(r.Body)
			close(done)
		})))
	defer srv.Close()
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	go func() {
		_, _ = pw.Write([]byte("a")) // then nothing: a client that stalls
	}()
	req, _ := http.NewRequest(http.MethodPost, srv.URL, pr)
	go func() {
		if res, derr := http.DefaultClient.Do(req); derr == nil {
			_ = res.Body.Close()
		}
	}()
	select {
	case <-done:
		if err == nil {
			t.Error("a stalled body was read to its end")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read deadline did not end a stalled body")
	}
}

// W1-16b: an id the shell put in the context (the framework's) is the one the answer carries.
func TestRequestIDKeepsTheIDTheShellJoined(t *testing.T) {
	var inner string
	h := transport.RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		inner = transport.RequestIDFrom(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req = req.WithContext(transport.WithRequestID(req.Context(), "framework-id"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-Id"); got != "framework-id" || inner != "framework-id" {
		t.Errorf("answer %q, context %q; want the joined id", got, inner)
	}
}

// S-19 criterion 1: the guard hands the actor it let through to OnActor, and the request goes
// on with the context OnActor returns; a refused request never reaches it.
type loggedKey struct{}

func TestS19_AC1TheGuardHandsTheActorToOnActor(t *testing.T) {
	var got []uuid.UUID
	c := cfg
	c.OnActor = func(ctx context.Context, actor uuid.UUID) context.Context {
		got = append(got, actor)
		return context.WithValue(ctx, loggedKey{}, actor.String())
	}
	var seen any
	h := transport.Guard(c)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Context().Value(loggedKey{})
	}))
	for _, auth := range []string{"Bearer wrong", "Bearer the-token"} {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("Authorization", auth)
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	if len(got) != 1 || got[0] != agent || seen != agent.String() {
		t.Errorf("OnActor saw %v and the handler %v; want the actor once", got, seen)
	}
}
