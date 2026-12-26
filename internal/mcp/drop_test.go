package mcp_test

import "testing"

func TestTaskDropTool(t *testing.T) {
	cs, _, err := connect(t, agentToken)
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
	} else if _, ok := out["dropped_children"]; ok {
		t.Errorf("a drop without cascade answers dropped_children: %v", out)
	}
}

func TestTaskDropToolCascades(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	var parent, out map[string]any
	remarshal(t, call(t, cs, "task_create", map[string]any{"title": "Parent"}).StructuredContent, &parent)
	ref, _ := parent["task"].(map[string]any)
	call(t, cs, "task_create", map[string]any{"title": "Kid", "parent_id": ref["id"]})
	remarshal(t, call(t, cs, "task_drop", map[string]any{"task": "ERG-1", "resolution": "obsolete", "reason": "x", "cascade": true}).StructuredContent, &out)
	kids, _ := out["dropped_children"].([]any)
	if len(kids) != 1 {
		t.Fatalf("task_drop with cascade: %v; want ERG-2 dropped too", out)
	}
	if kid, _ := kids[0].(map[string]any); kid["key"] != "ERG-2" || kid["status"] != "dropped" {
		t.Errorf("dropped_children: %v", kids)
	}
}
