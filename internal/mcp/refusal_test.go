package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestTS14_EveryToolRefuses is the refusal suite of the MCP surface (TS-14, DOD-S-20, E2.5),
// generated from the catalogue's MCP operations: a tool call with no identity or any bad token is
// HTTP 401 before MCP (MCP-12), a token whose actor or scopes lack the tool's capability is the
// tool error forbidden naming it, and a request over the limit is 413. Nothing is written.
func TestTS14_EveryToolRefuses(t *testing.T) {
	ctx := context.Background()
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	s := toolRefusals{
		t: t, url: srv.URL, bad: harness.BadTokens(t, h), lacking: harness.Lacking(t, h),
		owner: harness.Token(t, h, domain.OwnerHandle, nil, domain.AllCapabilities()),
	}
	s.args = toolArgs(t, session(t, srv.URL, s.owner))
	before, _ := h.Store.HighWaterSeq(ctx)
	for _, e := range ops.Catalogue() {
		if strings.Contains(strings.Join(surfaces(e), " "), string(domain.SurfaceMCP)) {
			s.tool(e)
		}
	}
	if after, _ := h.Store.HighWaterSeq(ctx); after != before {
		t.Errorf("refused calls wrote %d events", after-before)
	}
}

type toolRefusals struct {
	t          *testing.T
	url, owner string
	bad        map[string]string
	lacking    map[domain.Capability][2]string
	args       map[string]map[string]any
}

func (s toolRefusals) tool(e ops.Entry) {
	t := s.t
	name := mcp.ToolName(e.Name)
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": s.args[name]},
	})
	if err != nil {
		t.Fatal(err)
	}
	for kind, token := range s.bad {
		if status, code := post(t, s.url, token, string(body)); status != http.StatusUnauthorized || code != transport.CodeUnauthenticated {
			t.Errorf("%s with a %s token: %d %s", name, kind, status, code)
		}
	}
	for _, token := range s.lacking[e.Needs] {
		res, err := session(t, s.url, token).CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: s.args[name]})
		var te mcp.ToolError
		if err == nil {
			remarshal(t, res.StructuredContent, &te)
		}
		if err != nil || !res.IsError || te.Code != "forbidden" || !strings.Contains(te.Message, string(e.Needs)) {
			t.Errorf("%s lacking %s: %+v %v", name, e.Needs, te, err)
		}
	}
	if e.Kind == ops.KindWrite {
		s.keyless(name, e)
	}
	over := string(body) + strings.Repeat(" ", int(transport.LimitMCP.Body)+1-len(body))
	if status, code := post(t, s.url, s.owner, over); status != http.StatusRequestEntityTooLarge || code != transport.CodeLimitExceeded {
		t.Errorf("%s over the limit: %d %s", name, status, code)
	}
}

// keyless calls the write without an idempotency_key, as the owner and as a caller lacking its
// capability: both are validation_failed on idempotency_key, the key checked first (IK-1, IK-1a).
func (s toolRefusals) keyless(name string, e ops.Entry) {
	t := s.t
	args := maps.Clone(s.args[name])
	delete(args, "idempotency_key")
	for _, token := range []string{s.owner, s.lacking[e.Needs][0]} {
		res, err := session(t, s.url, token).CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
		var te mcp.ToolError
		if err == nil {
			remarshal(t, res.StructuredContent, &te)
		}
		if err != nil || !res.IsError || te.Code != "validation_failed" || !strings.Contains(fmt.Sprint(te.Details), "idempotency_key") {
			t.Errorf("%s without a key: %+v %v", name, te, err)
		}
	}
}

func surfaces(e ops.Entry) []string {
	out := make([]string, 0, len(e.Surfaces))
	for _, s := range e.Surfaces {
		out = append(out, string(s))
	}
	return out
}

func session(t *testing.T, url, token string) *sdk.ClientSession {
	t.Helper()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "ts14", Version: "1"}, nil).Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: url, HTTPClient: &http.Client{Transport: bearer{token: token}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// toolArgs makes each tool's required arguments from its input schema, so a call reaches the core.
func toolArgs(t *testing.T, cs *sdk.ClientSession) map[string]map[string]any {
	t.Helper()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, tool := range list.Tools {
		var schema struct {
			Required   []string                      `json:"required"`
			Properties map[string]struct{ Type any } `json:"properties"`
		}
		remarshal(t, tool.InputSchema, &schema)
		args := map[string]any{}
		for _, name := range schema.Required {
			args[name] = map[string]any{"string": "x", "integer": 1, "number": 1, "boolean": false, "array": []any{}}[typeOf(schema.Properties[name].Type)]
		}
		out[tool.Name] = args
	}
	return out
}

func typeOf(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return "string"
}

// post sends one JSON-RPC body to /mcp with the bearer and returns the status and the problem's
// code.
func post(t *testing.T, url, token, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = res.Body.Close() }()
	var p struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(res.Body).Decode(&p)
	return res.StatusCode, p.Code
}
