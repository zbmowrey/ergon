package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
)

func call(t *testing.T, cs *sdk.ClientSession, tool string, args map[string]any) *sdk.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: a protocol error: %v", tool, err)
	}
	return res
}

func toolCode(t *testing.T, res *sdk.CallToolResult) string {
	t.Helper()
	if !res.IsError {
		return ""
	}
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	return te.Code
}

func TestTaskGetOverMCP(t *testing.T) {
	cs, h, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	filed, err := h.CreateTask(context.Background(), domain.Caller{ActorID: cfg.Actor, Surface: domain.SurfaceMCP},
		ops.TaskInput{Fields: domain.Input{"title": "Over MCP", "effort": int64(3)}})
	if err != nil {
		t.Fatal(err)
	}
	got := call(t, cs, "task_get", map[string]any{"task": "ERG-1"})
	var task map[string]any
	remarshal(t, got.StructuredContent, &task)
	if got.IsError || task["id"] != filed.ID.String() || task["title"] != "Over MCP" || task["effort"] != float64(3) {
		t.Errorf("task_get: %v", task)
	}
	if _, ok := task["description"]; ok {
		t.Error("task_get sent a null (MCP-08 leaves nulls out)")
	}
	if code := toolCode(t, call(t, cs, "task_get", map[string]any{"task": "ERG-9"})); code != "not_found" {
		t.Errorf("an unknown key: %q, want not_found", code)
	}
}
