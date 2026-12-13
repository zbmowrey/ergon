package transport_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/transport"
)

// clock is a clock the test moves.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

func (c *clock) advance(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.t = c.t.Add(d) }

func newClock() *clock { return &clock{t: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)} }

func TestRatesCountEachCallerAndClassInMinuteWindows(t *testing.T) {
	c := newClock()
	r := transport.NewRates(c.now, map[transport.Class]int{transport.ClassRead: 2, transport.ClassWrite: 1})
	for i := range 2 {
		if d := r.Take(transport.ClassRead, "a"); !d.Allowed || d.Remaining != 1-i || d.Quota != 2 {
			t.Fatalf("call %d: %+v", i, d)
		}
	}
	c.advance(20 * time.Second)
	d := r.Take(transport.ClassRead, "a")
	if d.Allowed || d.Remaining != 0 || d.Reset != 40*time.Second {
		t.Fatalf("over the rate: %+v", d)
	}
	if !r.Take(transport.ClassRead, "b").Allowed || !r.Take(transport.ClassWrite, "a").Allowed {
		t.Error("another caller or another class shares a's count")
	}
	c.advance(40 * time.Second)
	if !r.Take(transport.ClassRead, "a").Allowed {
		t.Error("a new window did not start after a minute")
	}
}

func TestRatesForgetEndedWindows(t *testing.T) {
	c := newClock()
	r := transport.NewRates(c.now, nil)
	for i := range 5000 {
		r.Take(transport.ClassUnauthenticated, fmt.Sprint(i))
	}
	c.advance(time.Minute)
	if d := r.Take(transport.ClassUnauthenticated, "0"); !d.Allowed || d.Remaining != 59 {
		t.Errorf("after the sweep: %+v", d)
	}
}

func TestRateHeadersAndTheProblem(t *testing.T) {
	c := newClock()
	r := transport.NewRates(c.now, map[transport.Class]int{transport.ClassWrite: 1})
	h := http.Header{}
	r.Take(transport.ClassWrite, "a").Headers(h)
	if h.Get("RateLimit-Policy") != `"write";q=1;w=60` || h.Get("RateLimit") != `"write";r=0;t=60` || h.Get("Retry-After") != "" {
		t.Errorf("headers %v", h)
	}
	c.advance(1500 * time.Millisecond)
	d := r.Take(transport.ClassWrite, "a")
	d.Headers(h)
	p := d.Limited()
	if h.Get("Retry-After") != "59" || p.Status != http.StatusTooManyRequests || p.Code != "rate_limited" || p.Extra["retry_after_seconds"] != 59 {
		t.Errorf("refused: %v %+v", h, p)
	}
}

// S-08 criterion 2's guard half: calls with no valid token are limited per client address, and a
// valid token is not counted against them.
func TestS08_AC2_CallsWithNoValidTokenAreLimitedPerAddress(t *testing.T) {
	c := cfg
	c.Rates = transport.NewRates(newClock().now, map[transport.Class]int{transport.ClassUnauthenticated: 2})
	h := transport.RequestID(transport.Guard(c)(&caught{}))
	send := func(token, addr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.RemoteAddr = addr + ":5555"
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for i, want := range []int{401, 401, 429} {
		rec := send("wrong", "192.0.2.1")
		if rec.Code != want {
			t.Fatalf("bad token %d: %d, want %d", i, rec.Code, want)
		}
		if want == 429 {
			res := rec.Result()
			if problem(t, res)["code"] != "rate_limited" || res.Header.Get("Retry-After") == "" {
				t.Error("the 429 has no code or Retry-After")
			}
			_ = res.Body.Close()
		}
	}
	if send("the-token", "192.0.2.1").Code != http.StatusNoContent || send("wrong", "192.0.2.2").Code != 401 {
		t.Error("a valid token, or another address, was refused for the first address's bad tokens")
	}
}
