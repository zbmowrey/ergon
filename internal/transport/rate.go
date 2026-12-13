package transport

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Class is what a call counts against: reads, writes or uploads of one actor, or the calls with
// no valid token from one client address (04#11).
type Class string

// The classes.
const (
	ClassRead            Class = "read"
	ClassWrite           Class = "write"
	ClassUpload          Class = "upload"
	ClassUnauthenticated Class = "unauthenticated"
)

// CodeRateLimited is the API's code for a call over its rate (04#10): 429 with Retry-After.
const CodeRateLimited = "rate_limited"

// RateWindow is the window every rate counts over: a minute (04#11).
const RateWindow = time.Minute

// DefaultRates are 04#11's rates (provisional): calls a minute per actor for reads, writes and
// uploads, and per client address for calls with no valid token.
func DefaultRates() map[Class]int {
	return map[Class]int{
		ClassRead: domain.RateReads, ClassWrite: domain.RateWrites, ClassUpload: domain.RateUploads,
		ClassUnauthenticated: domain.RateUnauthenticated,
	}
}

// Rates counts calls per class and per caller in fixed windows of a minute. A caller is an actor
// (its id), never a token, so minting tokens does not raise the rate (S-08 criterion 2); the
// counts live in memory, which holds for v1's one web process (01#2, D-35). Safe for concurrent
// use.
type Rates struct {
	now    func() time.Time
	quota  map[Class]int
	mu     sync.Mutex
	counts map[rateKey]*window
}

type rateKey struct {
	class Class
	who   string
}

type window struct {
	start time.Time
	n     int
}

// NewRates returns the rates of quota (DefaultRates when nil) on the clock now.
func NewRates(now func() time.Time, quota map[Class]int) *Rates {
	if quota == nil {
		quota = DefaultRates()
	}
	return &Rates{now: now, quota: quota, counts: map[rateKey]*window{}}
}

// Decision is what taking one call from a rate answered: whether it is allowed, the quota, what
// is left of it and how long until the window starts again.
type Decision struct {
	Allowed   bool
	Class     Class
	Quota     int
	Remaining int
	Reset     time.Duration
}

// Take counts one call of who in class, and says whether it fits. A call over the quota is not
// counted, so a caller that waits Reset is let through.
func (r *Rates) Take(class Class, who string) Decision {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.counts) > 4096 {
		r.forget(now)
	}
	k := rateKey{class: class, who: who}
	w := r.counts[k]
	if w == nil || now.Sub(w.start) >= RateWindow {
		w = &window{start: now}
		r.counts[k] = w
	}
	d := Decision{Class: class, Quota: r.quota[class], Reset: RateWindow - now.Sub(w.start)}
	if w.n < d.Quota {
		w.n++
		d.Allowed = true
	}
	d.Remaining = d.Quota - w.n
	return d
}

// forget drops the windows that have ended, so callers that came once do not stay.
func (r *Rates) forget(now time.Time) {
	for k, w := range r.counts {
		if now.Sub(w.start) >= RateWindow {
			delete(r.counts, k)
		}
	}
}

// Headers sets the RateLimit-Policy and RateLimit fields of the IETF draft (04#11) on h, and
// Retry-After when the call was refused.
func (d Decision) Headers(h http.Header) {
	reset := max(1, int((d.Reset+time.Second-1)/time.Second))
	h.Set("RateLimit-Policy", fmt.Sprintf("%q;q=%d;w=%d", d.Class, d.Quota, int(RateWindow/time.Second)))
	h.Set("RateLimit", fmt.Sprintf("%q;r=%d;t=%d", d.Class, d.Remaining, reset))
	if !d.Allowed {
		h.Set("Retry-After", strconv.Itoa(reset))
	}
}

// Limited is the 429 rate_limited problem of a refused call: how long to wait is in Retry-After
// and in retry_after_seconds.
func (d Decision) Limited() Problem {
	reset := max(1, int((d.Reset+time.Second-1)/time.Second))
	return Problem{
		Status: http.StatusTooManyRequests, Code: CodeRateLimited,
		Detail: fmt.Sprintf("Over the %s rate of %d calls a minute; send it again in %d seconds.", d.Class, d.Quota, reset),
		Extra:  map[string]any{"limit": string(d.Class), "max": d.Quota, "retry_after_seconds": reset},
	}
}

// RateLimited counts each call of the actor the guard let through against class, and answers 429
// rate_limited past it; every counted answer carries the rate headers. No rates is no limit.
func RateLimited(rates *Rates, class Class, next http.Handler) http.Handler {
	if rates == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := IdentityFrom(r.Context())
		d := rates.Take(class, id.Actor.String())
		d.Headers(w.Header())
		if !d.Allowed {
			WriteProblem(w, r, d.Limited())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientAddress is the address a call came from, without its port.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
