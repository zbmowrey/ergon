package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// agentToken is the token of agent-0, on a server with agentConfig.
var agentToken = harness.TokenOf(harness.CountingID(900))

// agentConfig is a config that takes agentToken, checked by by: the server's own core, or another
// where the server's cannot read an actor.
func agentConfig(t *testing.T, by harness.Core) transport.Config {
	t.Helper()
	harness.SignIn(t, by, harness.CountingID(900))
	return transport.Config{Verify: by.Authenticate}
}

// bearer adds the token, and any extra headers, to every request the SDK client sends.
type bearer struct {
	token string
	extra map[string]string
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if b.token != "" {
		r.Header.Set("Authorization", "Bearer "+b.token)
	}
	for k, v := range b.extra {
		r.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, token string, change ...func(*ops.Ports)) (*sdk.ClientSession, harness.Core, error) {
	t.Helper()
	return connectWith(t, bearer{token: token}, change...)
}

func connectWith(t *testing.T, rt bearer, change ...func(*ops.Ports)) (*sdk.ClientSession, harness.Core, error) {
	t.Helper()
	h := harness.NewCore(t, change...)
	srv := httptest.NewServer(mcp.New(h.Core, agentConfig(t, h)))
	t.Cleanup(srv.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "mcp-test", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: srv.URL, HTTPClient: &http.Client{Transport: rt}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err == nil {
		t.Cleanup(func() { _ = cs.Close() })
	}
	return cs, h, err
}

// sessionPastTheGuard is agent-0's session on a fresh core, its token checked by another: where the
// core cannot read the actor, or it was disabled, the call itself is refused, not the bearer.
func sessionPastTheGuard(t *testing.T, change ...func(*ops.Ports)) (*sdk.ClientSession, harness.Core) {
	t.Helper()
	h := harness.NewCore(t, change...)
	harness.SignIn(t, h, harness.CountingID(900))
	srv := httptest.NewServer(mcp.New(h.Core, agentConfig(t, harness.NewCore(t))))
	t.Cleanup(srv.Close)
	return session(t, srv.URL, agentToken), h
}

func TestEveryCatalogueOperationOnMCPHasOneTool(t *testing.T) {
	list, err := ownerSession(t).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range list.Tools {
		got = append(got, tool.Name)
	}
	var want []string
	for _, e := range ops.Catalogue() {
		if slices.Contains(e.Surfaces, domain.SurfaceMCP) {
			want = append(want, mcp.ToolName(e.Name))
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("tools %v, catalogue offers %v on mcp (PL-6)", got, want)
	}
}

// ownerSession connects with an owner's token of every scope, which sees every tool (MCP-05).
func ownerSession(t *testing.T) *sdk.ClientSession {
	t.Helper()
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	return session(t, srv.URL, harness.Token(t, h, domain.OwnerHandle, nil, domain.AllCapabilities()))
}

func TestRefusalsAreToolErrors(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		code string
	}{
		{"task_create", map[string]any{"title": ""}, "validation_failed"},
		{"task_create", map[string]any{"title": "x", "custom": "not an object"}, "validation_failed"},
		{"task_create", map[string]any{"title": "x", "due_at": "yesterday"}, "validation_failed"},
		{"task_get", map[string]any{"task": "ERG-1"}, "not_found"},
		{"task_get", map[string]any{"task": harness.CountingID(77).String()}, "not_found"},
	} {
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatalf("%s %v: a protocol error, want a tool error: %v", c.tool, c.args, err)
		}
		var te mcp.ToolError
		remarshal(t, res.StructuredContent, &te)
		if !res.IsError || te.Code != c.code {
			t.Errorf("%s %v: isError %v, %+v; want %s", c.tool, c.args, res.IsError, te, c.code)
		}
		tc, ok := res.Content[0].(*sdk.TextContent)
		if !ok {
			t.Fatalf("content %T, want text", res.Content[0])
		}
		if !strings.Contains(tc.Text, c.code) {
			t.Errorf("text content %q does not carry the code", tc.Text)
		}
	}
}

func TestNoTokenIsRefusedBeforeMCP(t *testing.T) {
	for _, token := range []string{"", "wrong"} {
		if _, _, err := connect(t, token); err == nil {
			t.Errorf("token %q: connected", token)
		}
	}
}

func TestToolNames(t *testing.T) {
	if mcp.ToolName("task.create_batch") != "task_create_batch" {
		t.Error(mcp.ToolName("task.create_batch"))
	}
}

func remarshal(t *testing.T, from, to any) {
	t.Helper()
	b, err := json.Marshal(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, to); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
}

// MCP-09: a deadline is "unavailable" and retryable, anything else "internal" with the request id only.
func TestADeadlineIsUnavailableAndOtherErrorsAreInternal(t *testing.T) {
	t.Parallel()
	caller := domain.Caller{RequestID: "req-1"}
	for _, c := range []struct {
		err  error
		code string
	}{
		{context.DeadlineExceeded, "unavailable"},
		{errors.New("disk on fire"), "internal"},
	} {
		res := mcp.ToolErrorOf(context.Background(), caller, c.err)
		var te mcp.ToolError
		remarshal(t, res.StructuredContent, &te)
		if !res.IsError || te.Code != c.code || !te.Retryable || te.Details["request_id"] != "req-1" {
			t.Errorf("%v: isError %v, %+v; want %s, retryable, request id req-1", c.err, res.IsError, te, c.code)
		}
		if strings.Contains(te.Message, "disk") {
			t.Errorf("%v: the message leaks the cause: %q", c.err, te.Message)
		}
	}
}
