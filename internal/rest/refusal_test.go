package rest_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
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

// pathValues fill a route's parameters for the refusal suite; a route with a parameter not here
// fails the suite until it is added.
var pathValues = map[string]string{
	"task": "ERG-1", "actor": "agent-1", "lane": "any", "tag": "bug", "credential": harness.CountingID(1).String(), "key": "lease.seconds",
	"link": harness.CountingID(1).String(), "attachment": harness.CountingID(1).String(), "attempt": harness.CountingID(1).String(),
	"question": "Q-1", "comment": harness.CountingID(1).String(),
}

var param = regexp.MustCompile(`\{([a-z]+)\}`)

// TestTS14_EveryRouteRefuses is the refusal suite of the REST surface (TS-14, DOD-S-20, E2.5),
// generated from the route table, so a route added without the guard, the capability check or its
// limit fails it: no identity and each bad token is 401 unauthenticated (S-02 criterion 5), a
// token whose actor or whose scopes lack the operation's capability is 403 forbidden naming it
// (S-03 criteria 1 and 2), and a body over the route's limit is 413. Nothing is written.
func TestTS14_EveryRouteRefuses(t *testing.T) {
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	s := refusals{
		t: t, srv: rest.New(h.Core, c), bad: harness.BadTokens(t, h), lacking: harness.Lacking(t, h),
		owner: harness.Token(t, h, domain.OwnerHandle, nil, domain.AllCapabilities()),
	}
	before, _ := h.Store.HighWaterSeq(context.Background())
	for _, rt := range rest.Routes() {
		s.route(rt)
	}
	if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
		t.Errorf("refused calls wrote %d events", after-before)
	}
}

type refusals struct {
	t       *testing.T
	srv     http.Handler
	bad     map[string]string
	lacking map[domain.Capability][2]string
	owner   string
}

func (s refusals) route(rt rest.Route) {
	t := s.t
	i := slices.IndexFunc(ops.Catalogue(), func(e ops.Entry) bool { return e.Name == rt.Op })
	need := ops.Catalogue()[i].Needs
	path := rest.Prefix + param.ReplaceAllStringFunc(rt.Path, func(p string) string {
		v, ok := pathValues[strings.Trim(p, "{}")]
		if !ok {
			t.Fatalf("%s %s: give the refusal suite a value for %s", rt.Method, rt.Path, p)
		}
		return v
	})
	for kind, token := range s.bad {
		if p := s.send(rt.Method, path, token, 0, true); p.status != http.StatusUnauthorized || p.code != "unauthenticated" {
			t.Errorf("%s %s with a %s token: %d %s", rt.Method, rt.Path, kind, p.status, p.code)
		}
	}
	for which, token := range s.lacking[need] {
		if p := s.send(rt.Method, path, token, 0, true); p.status != http.StatusForbidden || p.code != "forbidden" || !strings.Contains(p.detail, string(need)) {
			t.Errorf("%s %s with %s lacking %s: %d %s %q", rt.Method, rt.Path, []string{"the actor", "the scopes"}[which], need, p.status, p.code, p.detail)
		}
	}
	if rt.Method != http.MethodGet {
		s.keyless(rt, path)
	}
	if p := s.send(rt.Method, path, s.owner, rt.Limit.Body+1, true); p.status != http.StatusRequestEntityTooLarge || p.code != "limit_exceeded" {
		t.Errorf("%s %s with a body over its limit: %d %s", rt.Method, rt.Path, p.status, p.code)
	}
}

// keyless sends the write rt without an Idempotency-Key, from the owner and from a caller lacking
// its capability: both are 400 idempotency_key_required, the key checked first (IK-1, IK-1a).
func (s refusals) keyless(rt rest.Route, path string) {
	t := s.t
	i := slices.IndexFunc(ops.Catalogue(), func(e ops.Entry) bool { return e.Name == rt.Op })
	for who, token := range map[string]string{"the owner": s.owner, "a caller lacking the capability": s.lacking[ops.Catalogue()[i].Needs][0]} {
		if p := s.send(rt.Method, path, token, 0, false); p.status != http.StatusBadRequest || p.code != transport.CodeIdempotencyKeyRequired {
			t.Errorf("%s %s without a key from %s: %d %s", rt.Method, rt.Path, who, p.status, p.code)
		}
	}
}

// send makes one request with "{}" as its body, declared as size bytes when size is not 0; a
// write carries a fresh Idempotency-Key when keyed.
func (s refusals) send(method, path, bearer string, size int64, keyed bool) problemOf {
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if keyed && method != http.MethodGet {
		req.Header.Set(transport.IdempotencyKeyHeader, uuid.NewString())
	}
	if size > 0 {
		req.ContentLength = size
	}
	rec := httptest.NewRecorder()
	s.srv.ServeHTTP(rec, req)
	p := decode(s.t, replyOf(s.t, rec))
	code, _ := p["code"].(string)
	detail, _ := p["detail"].(string)
	return problemOf{status: rec.Code, code: code, detail: detail}
}

type problemOf struct {
	status       int
	code, detail string
}
