package rest_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// ownerTokens issues n tokens of the owner and returns their secrets.
func ownerTokens(t *testing.T, h harness.Core, n int) []string {
	t.Helper()
	owner := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: "t"}
	out := make([]string, 0, n)
	for i := range n {
		got, err := h.IssueCredential(context.Background(), owner, ops.CredentialIssueInput{Credential: domain.CredentialIssue{
			Actor: domain.OwnerHandle, Name: "rate-" + string(rune('a'+i)), Scopes: domain.AllCapabilities(),
		}})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, got.Secret)
	}
	return out
}

// S-08 criterion 2 on REST: an actor over its rate is refused with how long to wait, and a second
// token of the same actor does not raise the rate; reads and writes count apart.
func TestS08_AC2_AnActorsRateHoldsAcrossItsTokens(t *testing.T) {
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	c.Rates = transport.NewRates(h.Clock.Now, map[transport.Class]int{transport.ClassRead: 2, transport.ClassWrite: 1})
	srv := rest.New(h.Core, c)
	tokens := ownerTokens(t, h, 2)
	send := func(method, path, token, body string) *reply {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		keyWrite(req)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return replyOf(t, rec)
	}
	if res := send("GET", "/api/v1/actors/me", tokens[0], ""); res.StatusCode != http.StatusOK || res.Header.Get("RateLimit") != `"read";r=1;t=60` {
		t.Fatalf("first read: %d %v", res.StatusCode, res.Header)
	}
	send("GET", "/api/v1/lanes", tokens[0], "")
	h.Clock.Advance(15 * time.Second)
	res := send("GET", "/api/v1/actors/me", tokens[1], "")
	p := wantProblem(t, res, http.StatusTooManyRequests, "rate_limited")
	if res.Header.Get("Retry-After") != "45" || p["retry_after_seconds"] != float64(45) {
		t.Errorf("the other token's read: Retry-After %q, %v", res.Header.Get("Retry-After"), p)
	}
	if res := send("POST", "/api/v1/tasks", tokens[1], `{"title":"t"}`); res.StatusCode != http.StatusCreated {
		t.Errorf("a write counts apart from reads: %d", res.StatusCode)
	}
	wantProblem(t, send("POST", "/api/v1/tasks", tokens[0], `{"title":"u"}`), http.StatusTooManyRequests, "rate_limited")
	h.Clock.Advance(45 * time.Second)
	if res := send("GET", "/api/v1/actors/me", tokens[1], ""); res.StatusCode != http.StatusOK {
		t.Errorf("after the wait: %d", res.StatusCode)
	}
}

func TestEveryRouteHasTheRateOfItsKind(t *testing.T) {
	for _, rt := range rest.Routes() {
		e, _ := ops.EntryNamed(rt.Op)
		want := transport.Class(e.Kind)
		if rt.Limit == transport.LimitUpload {
			want = transport.ClassUpload // 04#11: uploads have their own rate
		}
		if rt.Class() != want {
			t.Errorf("%s %s counts as %s, want %s", rt.Method, rt.Path, rt.Class(), want)
		}
	}
	if (rest.Route{Op: "attachment.upload", Limit: transport.LimitUpload}).Class() != transport.ClassUpload {
		t.Error("an upload route does not count as an upload")
	}
}
