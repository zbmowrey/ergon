package mcp_test

import "testing"

func TestTaskCloseAndReopenTools(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "Over MCP"})
	for tool, args := range map[string]map[string]any{"task_close": {"reason": "x"}, "task_reopen": {"task": "ERG-1", "ready": "yes"}} {
		if res := call(t, cs, tool, args); toolCode(t, res) != "validation_failed" {
			t.Errorf("%s %v: %v", tool, args, res.StructuredContent)
		}
	}
	for _, step := range [][2]string{{"task_close", "done"}, {"task_reopen", "inbox"}} { // in order: a map's is random
		tool, want := step[0], step[1]
		res := call(t, cs, tool, map[string]any{"task": "ERG-1", "reason": "x"})
		var out map[string]any
		remarshal(t, res.StructuredContent, &out)
		if task, _ := out["task"].(map[string]any); res.IsError || task["status"] != want {
			t.Errorf("%s: %v", tool, out)
		}
	}
}
