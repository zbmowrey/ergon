package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
)

// 10#7: every tools/call is reported with its tool and outcome; a name the server does not
// offer is reported as unknown, so a caller cannot grow the label set.
func TestS19_AC2EachToolCallIsReportedWithItsOutcome(t *testing.T) {
	var (
		mu   sync.Mutex
		seen []string
	)
	h := harness.NewCore(t)
	observed := agentConfig(t, h)
	observed.OnTool = func(tool, outcome string) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, tool+" "+outcome)
	}
	srv := httptest.NewServer(mcp.New(h.Core, observed))
	t.Cleanup(srv.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "observe-test", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer{token: agentToken}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	ctx := context.Background()
	if _, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "task_create", Arguments: map[string]any{"title": "ok", "idempotency_key": "observe-ok"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "task_create", Arguments: map[string]any{"title": "", "idempotency_key": "observe-refused"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "no_such_tool_" + "x", Arguments: map[string]any{}}); err == nil {
		t.Fatal("an unknown tool was answered")
	}
	if _, err := cs.ListTools(ctx, nil); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []string{"task_create ok", "task_create refused", "unknown error"}
	if len(seen) != len(want) {
		t.Fatalf("reported %v, want %v (tools/list is not a tool call)", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Errorf("call %d reported %q, want %q", i, seen[i], want[i])
		}
	}
}
