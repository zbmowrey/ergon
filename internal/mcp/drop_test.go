package mcp_test

import "testing"

func TestTaskDropTool(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "Over MCP"})
	for _, args := range []map[string]any{{"resolution": "obsolete", "reason": "x"}, {"task": "ERG-1", "resolution": 7, "reason": "x"}} {
		if res := call(t, cs, "task_drop", args); toolCode(t, res) != "validation_failed" {
			t.Errorf("%v: %v", args, res.StructuredContent)
		}
	}
	res := call(t, cs, "task_drop", map[string]any{"task": "ERG-1", "resolution": "obsolete", "reason": "not needed"})
	var out map[string]any
	remarshal(t, res.StructuredContent, &out)
	if task, _ := out["task"].(map[string]any); res.IsError || task["status"] != "dropped" {
		t.Errorf("task_drop: %v", out)
	}
}
