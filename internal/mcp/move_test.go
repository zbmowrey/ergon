package mcp_test

import "testing"

func TestTaskMoveTool(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "First"})
	call(t, cs, "task_create", map[string]any{"title": "Second"})
	for _, args := range []map[string]any{{"before": "ERG-1", "expected_version": 1}, {"task": "ERG-2", "before": 7, "expected_version": 1}} {
		if res := call(t, cs, "task_move", args); toolCode(t, res) != "validation_failed" {
			t.Errorf("%v: %v", args, res.StructuredContent)
		}
	}
	res := call(t, cs, "task_move", map[string]any{"task": "ERG-2", "top": "high", "expected_version": 1})
	var out map[string]any
	remarshal(t, res.StructuredContent, &out)
	if res.IsError || out["priority"] != "high" {
		t.Errorf("task_move: %v", out)
	}
}
