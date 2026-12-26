package mcp_test

import "testing"

func TestAttachmentAddAndTaskGetInclude(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "Over MCP"})
	added := call(t, cs, "attachment_add", map[string]any{"task": "ERG-1", "kind": "pull_request", "repo": "o/r", "external_id": "7"})
	var out map[string]any
	remarshal(t, added.StructuredContent, &out)
	if added.IsError || out["task"] == nil || out["attachment"].(map[string]any)["external_id"] != "7" { //nolint:forcetypeassert // the test reads its own answer
		t.Fatalf("attachment_add: %v %v", added.IsError, out)
	}
	if res := call(t, cs, "attachment_add", map[string]any{"kind": "link", "url": "https://example.test"}); toolCode(t, res) != "validation_failed" {
		t.Errorf("no task: %v", res.StructuredContent)
	}
	if res := call(t, cs, "attachment_add", map[string]any{"task": "ERG-1", "kind": "link", "url": "example.test"}); toolCode(t, res) != "validation_failed" {
		t.Errorf("a link with no scheme: %v", res.StructuredContent)
	}
	got := call(t, cs, "task_get", map[string]any{"task": "ERG-1", "include": []string{"attachments"}})
	var task map[string]any
	remarshal(t, got.StructuredContent, &task)
	if list, _ := task["attachments"].([]any); got.IsError || len(list) != 1 {
		t.Errorf("task_get with include: %v", task)
	}
	if res := call(t, cs, "task_get", map[string]any{"task": "ERG-1", "include": []string{"attempts"}}); toolCode(t, res) != "validation_failed" {
		t.Errorf("include=attempts: %v", res.StructuredContent)
	}
}
