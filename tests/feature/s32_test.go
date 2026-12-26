package feature_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/tests"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/services"
)

// S-32's clauses that need a token of an actor other than the owner, which the black-box suite has
// none of (P2-f): the shell's core and database, and a REST handler that takes the actor's credential.

// asActor saves an agent with caps through the shell's core.
func asActor(ctx context.Context, t *testing.T, handle string, caps ...domain.Capability) domain.Actor {
	t.Helper()
	in := ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: handle, DisplayName: "Worker", Kind: domain.ActorAgent, AgentKind: new("claude-code"), Capabilities: caps,
	}}
	saved, err := services.From(ctx).Core.SaveActor(ctx, ownerCaller, in)
	if err != nil {
		t.Fatalf("actor.save %s: %v", handle, err)
	}
	return saved.Actor
}

// withCredential is asActor with a token of the actor's own, and the REST handler that takes it.
func withCredential(ctx context.Context, t *testing.T, handle string, caps ...domain.Capability) (h http.Handler, token string) {
	t.Helper()
	core := services.From(ctx).Core
	issued, err := core.IssueCredential(ctx, ownerCaller, ops.CredentialIssueInput{Credential: domain.CredentialIssue{
		Actor: asActor(ctx, t, handle, caps...).Handle, Name: "s32", Scopes: caps,
	}})
	if err != nil {
		t.Fatalf("credential.issue %s: %v", handle, err)
	}
	return rest.New(core, transport.Config{Verify: core.Authenticate}), issued.Secret
}

// call is one request: its method, path under the API's prefix and body.
type call struct{ method, path, body string }

// send makes c in ctx, the application's, with the token, as the shell's routes would.
func send(ctx context.Context, h http.Handler, token string, c call) int {
	method, path, body := c.method, c.path, c.body
	req := httptest.NewRequestWithContext(ctx, method, rest.Prefix+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		req.Header.Set("Idempotency-Key", tests.FreshKey())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestS32_AC3_ADisabledActorsTokenStopsWorking(t *testing.T) {
	ctx := surfaces(t).Context()
	h, token := withCredential(ctx, t, "s32-ac3-worker", domain.CapRead)
	if code := send(ctx, h, token, call{http.MethodGet, "/actors/me", ""}); code != http.StatusOK {
		t.Fatalf("before: %d", code)
	}
	if _, err := services.From(ctx).Core.DisableActor(ctx, ownerCaller, ops.ActorDisableInput{Handle: "s32-ac3-worker"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/actors/me", "/tasks/ERG-1", "/events"} {
		if code := send(ctx, h, token, call{http.MethodGet, path, ""}); code != http.StatusUnauthorized {
			t.Errorf("GET %s with the disabled actor's token: %d", path, code)
		}
	}
}

func TestS32_AC5_AnActorWithoutAdminChangesNoSetUp(t *testing.T) {
	ctx := surfaces(t).Context()
	s := services.From(ctx)
	h, token := withCredential(ctx, t, "s32-ac5-producer", domain.CapRead, domain.CapProduce, domain.CapConsume, domain.CapDispatch, domain.CapRelay)
	before, err := s.Core.ListEvents(ctx, ownerCaller, ops.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []call{
		{http.MethodPut, "/actors/s32-ac5-new", `{"display_name":"New","kind":"agent","agent_kind":"x","capabilities":["read"]}`},
		{http.MethodPost, "/actors/s32-ac5-producer/disable", ""},
		{http.MethodPut, "/lanes/s32-ac5-lane", `{"name":"Lane"}`},
		{http.MethodPost, "/lanes/any/archive", ""},
	} {
		if code := send(ctx, h, token, c); code != http.StatusForbidden {
			t.Errorf("%s %s without admin: %d", c.method, c.path, code)
		}
	}
	after, err := s.Core.ListEvents(ctx, ownerCaller, ops.EventFilter{})
	if err != nil || after.HighWaterSeq != before.HighWaterSeq {
		t.Errorf("a refused set-up change wrote events: %d before, %d after (%v)", before.HighWaterSeq, after.HighWaterSeq, err)
	}
}
