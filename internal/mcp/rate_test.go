package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// S-08 criterion 2 on MCP: the actor's rate is one across REST and MCP; a tool call past it is a
// retryable tool error rate_limited that says how long to wait.
func TestS08_AC2_TheRateIsOneAcrossSurfaces(t *testing.T) {
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate, Rates: transport.NewRates(h.Clock.Now, map[transport.Class]int{transport.ClassRead: 1, transport.ClassWrite: 5})}
	got, err := h.IssueCredential(context.Background(), domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: "t"},
		ops.CredentialIssueInput{Credential: domain.CredentialIssue{Actor: domain.OwnerHandle, Name: "rate", Scopes: domain.AllCapabilities()}})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/actors/me", nil)
	req.Header.Set("Authorization", "Bearer "+got.Secret)
	rec := httptest.NewRecorder()
	rest.New(h.Core, c).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("the REST read: %d", rec.Code)
	}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "t", Version: "0"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer{token: got.Secret}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	res := call(t, cs, "actor_me", map[string]any{})
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	if !res.IsError || te.Code != "rate_limited" || !te.Retryable || te.Details["retry_after_seconds"] != float64(60) {
		t.Errorf("the MCP read after the REST one: %+v", te)
	}
	if res := call(t, cs, "task_create", map[string]any{"title": "t"}); res.IsError {
		t.Errorf("a write counts apart: %+v", res.StructuredContent)
	}
}
