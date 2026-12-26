package mcp_test

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestMCP05_ToolsListShowsOnlyWhatTheCallerMayCall: tools/list holds only the tools the caller's
// capabilities allow, its actor's narrowed by its token's scopes (05#4, MCP-05). The owner's
// token of every scope sees every tool; a read-only token sees the reads; a token lacking any one
// capability sees every tool but those needing it. A tool left out of the list and called
// anyway is the tool error forbidden naming the capability, never "unknown tool".
func TestMCP05_ToolsListShowsOnlyWhatTheCallerMayCall(t *testing.T) {
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	owner := session(t, srv.URL, harness.Token(t, h, domain.OwnerHandle, nil, domain.AllCapabilities()))
	if got, want := listed(t, owner), allowedTools(domain.AllCapabilities()); !slices.Equal(got, want) {
		t.Errorf("the owner sees %v, want every tool %v", got, want)
	}
	args := toolArgs(t, owner)
	read := []domain.Capability{domain.CapRead}
	reader := session(t, srv.URL, harness.Token(t, h, "reader", read, read))
	got, want := listed(t, reader), allowedTools(read)
	if !slices.Equal(got, want) || slices.Contains(got, "task_create") {
		t.Errorf("a read-only token sees %v, want the reads %v", got, want)
	}
	hiddenRefuses(t, reader, []string{"task_create"}, args)
	for need, tokens := range harness.Lacking(t, h) {
		want := allowedTools(harness.LackingCaps(need))
		for _, token := range tokens {
			cs := session(t, srv.URL, token)
			if got := listed(t, cs); !slices.Equal(got, want) {
				t.Errorf("a token lacking %s sees %v, want %v", need, got, want)
			}
			hiddenRefuses(t, cs, hidden(want), args)
		}
	}
}

// listed is the names of the tools cs's tools/list holds, sorted. The list is marked private:
// it is this caller's.
func listed(t *testing.T, cs *sdk.ClientSession) []string {
	t.Helper()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if list.CacheScope != "private" {
		t.Errorf("tools/list cacheScope %q, want private: the list differs by caller", list.CacheScope)
	}
	names := make([]string, 0, len(list.Tools))
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

// allowedTools is the MCP tools whose operations caps allow, sorted.
func allowedTools(caps []domain.Capability) []string {
	var out []string
	for _, e := range ops.Catalogue() {
		if slices.Contains(e.Surfaces, domain.SurfaceMCP) && e.Allows(caps) {
			out = append(out, mcp.ToolName(e.Name))
		}
	}
	slices.Sort(out)
	return out
}

// hidden is the MCP tools not in shown.
func hidden(shown []string) []string {
	var out []string
	for _, name := range allowedTools(domain.AllCapabilities()) {
		if !slices.Contains(shown, name) {
			out = append(out, name)
		}
	}
	return out
}

func hiddenRefuses(t *testing.T, cs *sdk.ClientSession, tools []string, args map[string]map[string]any) {
	t.Helper()
	for _, name := range tools {
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args[name]})
		if err != nil {
			t.Errorf("%s, not listed: a protocol error, want the tool error forbidden: %v", name, err)
			continue
		}
		var te mcp.ToolError
		remarshal(t, res.StructuredContent, &te)
		if !res.IsError || te.Code != "forbidden" || te.Details["capability"] == "" {
			t.Errorf("%s, not listed: %+v, want forbidden naming the capability", name, te)
		}
	}
}
