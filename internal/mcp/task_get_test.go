package mcp_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/mcp"
)

// TestTaskGetSummaryViewOverMCP: view summary answers the summary view; a view it does not know,
// or include beside it, is refused naming the argument; an unknown key names the closest (P-20).
func TestTaskGetSummaryViewOverMCP(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	if res := call(t, cs, "task_create", map[string]any{"title": "Sum", "idempotency_key": "k-1"}); res.IsError {
		t.Fatal(res)
	}
	var got map[string]any
	remarshal(t, call(t, cs, "task_get", map[string]any{"task": "ERG-1", "view": "summary"}).StructuredContent, &got)
	if got["key"] != "ERG-1" || got["title"] != "Sum" || got["url"] != "/t/ERG-1" || got["truncated"] != false || got["notes"] == nil {
		t.Errorf("summary: %v", got)
	}
	if _, ok := got["effort"]; ok {
		t.Errorf("the summary holds effort: %v", got)
	}
	for _, args := range []map[string]any{
		{"task": "ERG-1", "view": "short"},
		{"task": "ERG-1", "view": "summary", "include": []string{"links"}},
	} {
		if code := toolCode(t, call(t, cs, "task_get", args)); code != "validation_failed" {
			t.Errorf("%v: %q", args, code)
		}
	}
	var te mcp.ToolError
	remarshal(t, call(t, cs, "task_get", map[string]any{"task": "ERG-2", "view": "summary"}).StructuredContent, &te)
	if closest, _ := te.Details["closest"].([]any); te.Code != "not_found" || len(closest) != 1 || closest[0] != "ERG-1" {
		t.Errorf("not_found: %+v", te)
	}
}
