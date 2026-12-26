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
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestACredentialsScopesNarrowItsTools: a token issued with read only reads, and a write it lacks
// the scope for is refused naming it, though its actor holds produce (04#3.2).
func TestACredentialsScopesNarrowItsTools(t *testing.T) {
	ctx := context.Background()
	h := harness.NewCore(t)
	issued, err := h.IssueCredential(ctx, domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI}, ops.CredentialIssueInput{
		Credential: domain.CredentialIssue{Actor: harness.Agent(1).Handle, Name: "reader", Scopes: []domain.Capability{domain.CapRead}},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "mcp-test", Version: "1"}, nil).Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer{token: issued.Secret}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	me, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "actor_me", Arguments: map[string]any{}})
	if err != nil || me.IsError {
		t.Fatalf("actor_me with a read token: %+v %v", me, err)
	}
	var who struct {
		Credential struct {
			ID     string   `json:"id"`
			Scopes []string `json:"scopes"`
		} `json:"credential"`
		Effective []string `json:"effective_capabilities"`
	}
	remarshal(t, me.StructuredContent, &who)
	if who.Credential.ID != issued.Credential.ID.String() || len(who.Credential.Scopes) != 1 || len(who.Effective) != 1 || who.Effective[0] != "read" {
		t.Errorf("actor_me with a read token: %+v (04#3.3)", who)
	}
	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "task_create", Arguments: map[string]any{"title": "x", "idempotency_key": "read-token-write"}})
	if err != nil {
		t.Fatal(err)
	}
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	if !res.IsError || te.Code != "forbidden" || te.Message != "task.create needs the produce scope, which the token lacks" {
		t.Errorf("task_create with a read token: %+v", te)
	}
}
