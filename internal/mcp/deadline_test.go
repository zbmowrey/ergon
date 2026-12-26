package mcp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// slowUnit does a unit's work and then holds it open until the call's context ends.
type slowUnit struct{ ops.UnitOfWork }

func (u slowUnit) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	return u.UnitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := fn(ctx); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
}

// MCP-09, 05#13: a call that passes its deadline is answered, with unavailable, on each protocol
// version, and leaves nothing behind. The answer was an empty 200 (ERG-1824).
func TestACallPastItsDeadlineIsAnswered(t *testing.T) {
	h := harness.NewCore(t, func(p *ops.Ports) { p.Unit = slowUnit{p.Unit} })
	limit := transport.LimitMCP
	limit.Timeout = 50 * time.Millisecond
	srv := httptest.NewServer(mcp.NewLimited(h.Core, agentConfig(t, h), limit))
	t.Cleanup(srv.Close)
	before, err := h.Store.HighWaterSeq(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for version, call := range map[string]func(*testing.T, string) *sdk.CallToolResult{
		"2026-07-28": callCurrent, "2025-11-25": callHandshake,
	} {
		t.Run(version, func(t *testing.T) {
			res := call(t, srv.URL)
			var te mcp.ToolError
			remarshal(t, res.StructuredContent, &te)
			if !res.IsError || te.Code != "unavailable" || !te.Retryable {
				t.Errorf("isError %v, %+v; want a retryable unavailable", res.IsError, te)
			}
		})
	}
	if after, err := h.Store.HighWaterSeq(context.Background()); err != nil || after != before {
		t.Errorf("the calls left %d events, %v; want none", after-before, err)
	}
}

// callCurrent files a task through the SDK's client, which speaks the current version.
func callCurrent(t *testing.T, url string) *sdk.CallToolResult {
	t.Helper()
	cs := session(t, url, agentToken)
	if v := cs.InitializeResult().ProtocolVersion; v != "2026-07-28" {
		t.Fatalf("the client speaks %s", v)
	}
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "task_create", Arguments: map[string]any{"title": "late", "idempotency_key": "late-current"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// callHandshake files a task as a client of the version before.
func callHandshake(t *testing.T, url string) *sdk.CallToolResult {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"task_create","arguments":{"title":"late","idempotency_key":"late-handshake"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"Authorization": "Bearer " + agentToken, "Content-Type": "application/json",
		"Accept": "application/json, text/event-stream", "Mcp-Protocol-Version": "2025-11-25",
	} {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		Result *sdk.CallToolResult `json:"result"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Result == nil {
		t.Fatalf("%d, body %q: %v", res.StatusCode, body, err)
	}
	return answer.Result
}
