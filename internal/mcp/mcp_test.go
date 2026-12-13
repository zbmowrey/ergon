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

var cfg = transport.Config{Token: "t", Actor: harness.CountingID(900)}

// bearer adds the token to every request the SDK client sends.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if b.token != "" {
		r.Header.Set("Authorization", "Bearer "+b.token)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, token string, change ...func(*ops.Ports)) (*sdk.ClientSession, harness.Core, error) {
	t.Helper()
	h := harness.NewCore(t, change...)
	srv := httptest.NewServer(mcp.New(h.Core, cfg))
	t.Cleanup(srv.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "mcp-test", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer{token}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err == nil {
		t.Cleanup(func() { _ = cs.Close() })
	}
	return cs, h, err
}

func TestEveryCatalogueOperationOnMCPHasOneTool(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	list, err := cs.ListTools(context.Background(), nil)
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

func TestProbeToolsWriteAndRead(t *testing.T) {
	cs, h, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "probe_write", Arguments: map[string]any{
		"label": "over mcp", "tags": []string{"x"}, "payload": map[string]any{"k": 1}, "bytes": "AAH/", "seen_at": "2026-12-12T01:02:03Z",
	}})
	if err != nil || res.IsError {
		t.Fatalf("probe_write: %v %+v", err, res)
	}
	var p mcp.Probe
	remarshal(t, res.StructuredContent, &p)
	if p.ID != harness.CountingID(1).String() || p.Label != "over mcp" || p.Bytes != "AAH/" || p.SeenAt == nil || *p.SeenAt != "2026-12-12T01:02:03.000000Z" {
		t.Errorf("probe_write: %+v", p)
	}
	b := h.Signals.Batches()
	if len(b) != 1 || b[0][0].Action != ops.SignalProbeWritten {
		t.Errorf("signals %v", b)
	}

	res, err = cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "probe_read", Arguments: map[string]any{"id": p.ID}})
	if err != nil || res.IsError {
		t.Fatalf("probe_read: %v %+v", err, res)
	}
	var got mcp.Probe
	remarshal(t, res.StructuredContent, &got)
	if got.Label != "over mcp" || got.CreatedAt != p.CreatedAt {
		t.Errorf("probe_read: %+v", got)
	}
}

func TestRefusalsAreToolErrors(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		code string
	}{
		{"probe_write", map[string]any{"label": ""}, "validation_failed"},
		{"probe_write", map[string]any{"label": "x", "bytes": "not base64!"}, "validation_failed"},
		{"probe_write", map[string]any{"label": "x", "seen_at": "yesterday"}, "validation_failed"},
		{"probe_read", map[string]any{"id": "ERG-1"}, "not_found"},
		{"probe_read", map[string]any{"id": harness.CountingID(77).String()}, "not_found"},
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
