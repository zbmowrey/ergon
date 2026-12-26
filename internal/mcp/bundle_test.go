package mcp_test

import (
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestTaskBundleOverMCP: task_bundle answers the bundle; with format brief the one text block is
// the Markdown and the structured result {key, brief} (FX-23); a format or budget it does not take
// is refused naming the argument (W3-04).
func TestTaskBundleOverMCP(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	if res := call(t, cs, "task_create", map[string]any{"title": "Bundled", "scope": "Only this", "idempotency_key": "k-1"}); res.IsError {
		t.Fatal(res)
	}
	var got map[string]any
	remarshal(t, call(t, cs, "task_bundle", map[string]any{"task": "ERG-1"}).StructuredContent, &got)
	if task, _ := got["task"].(map[string]any); task["scope"] != "Only this" || task["goal"] != nil || got["available_operations"] == nil {
		t.Errorf("bundle: %v", got)
	}
	res := call(t, cs, "task_bundle", map[string]any{"task": "ERG-1", "format": "brief"})
	text, _ := res.Content[0].(*sdk.TextContent)
	remarshal(t, res.StructuredContent, &got)
	if text == nil || !strings.HasPrefix(text.Text, "# ERG-1 · Bundled\n") || got["brief"] != text.Text || got["key"] != "ERG-1" || got["truncated"] != nil {
		t.Errorf("brief: %v %+v", got, res.Content)
	}
	for _, args := range []map[string]any{{"task": "ERG-1", "format": "html"}, {"task": "ERG-1", "max_bytes": 204801}} {
		if code := toolCode(t, call(t, cs, "task_bundle", args)); code != "validation_failed" {
			t.Errorf("%v: %q", args, code)
		}
	}
}
