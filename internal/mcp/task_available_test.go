package mcp_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestTaskGetNamesTheToolsTheBundleNames: available_operations are tool names on MCP (05#5.6), the
// same from task_get and task_bundle; include=comments adds the comments.
func TestTaskGetNamesTheToolsTheBundleNames(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "Open to whom"})
	call(t, cs, "comment_add", map[string]any{"task": "ERG-1", "body": "a note"})
	var got, bundle map[string]any
	remarshal(t, call(t, cs, "task_get", map[string]any{"task": "ERG-1", "include": []string{"comments"}}).StructuredContent, &got)
	remarshal(t, call(t, cs, "task_bundle", map[string]any{"task": "ERG-1"}).StructuredContent, &bundle)
	names, _ := got["available_operations"].([]any)
	if !slices.Contains(names, any("task_ready")) || slices.Contains(names, any("task_reopen")) || !reflect.DeepEqual(got["available_operations"], bundle["available_operations"]) {
		t.Errorf("task_get names %v, task_bundle %v", names, bundle["available_operations"])
	}
	if list, _ := got["comments"].([]any); len(list) != 1 || got["comments_next_cursor"] != nil {
		t.Errorf("comments: %v, cursor %v", got["comments"], got["comments_next_cursor"])
	}
	call(t, cs, "comment_add", map[string]any{"task": "ERG-1", "body": strings.Repeat("x", 40<<10)})
	remarshal(t, call(t, cs, "task_get", map[string]any{"task": "ERG-1", "include": []string{"comments"}}).StructuredContent, &got)
	if list, _ := got["comments"].([]any); len(list) != 1 || got["comments_next_cursor"] == nil {
		t.Errorf("a comment past 32 KB: %d comments, cursor %v; want the first and a cursor", len(list), got["comments_next_cursor"])
	}
}
