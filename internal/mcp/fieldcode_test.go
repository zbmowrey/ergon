package mcp_test

import (
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/mcp"
)

// S-07 criterion 2 over MCP: the tool error names each failing field with its code, and a field
// over its limit with the limit.
func TestS07_AC2_EachFailingFieldHasItsCodeOverMCP(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	if te, got := fieldsOf(t, call(t, cs, "task_create", map[string]any{"title": "t", "effort": "three"})); te.Code != "validation_failed" || got["effort"]["code"] != "wrong_type" {
		t.Fatalf("want validation_failed with effort wrong_type, got %+v", te)
	}
	_, got := fieldsOf(t, call(t, cs, "task_create", map[string]any{"title": strings.Repeat("x", 201), "type": "nope"}))
	if got["title"]["code"] != "too_long" || got["title"]["max"] != float64(200) || got["type"]["code"] != "not_allowed" {
		t.Errorf("fields: %v", got)
	}
}

// fieldsOf is a tool error and its fields by name.
func fieldsOf(t *testing.T, res *sdk.CallToolResult) (mcp.ToolError, map[string]map[string]any) {
	t.Helper()
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	fields, _ := te.Details["fields"].([]any)
	got := map[string]map[string]any{}
	for _, f := range fields {
		m, _ := f.(map[string]any)
		name, _ := m["field"].(string)
		got[name] = m
	}
	return te, got
}
