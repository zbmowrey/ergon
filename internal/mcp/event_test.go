package mcp_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/mcp"
)

func TestEventListAndTaskHistoryOverMCP(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"one", "two", "three"} {
		call(t, cs, "task_create", map[string]any{"title": title})
	}
	var first mcp.EventPage
	remarshal(t, call(t, cs, "event_list", map[string]any{"after_seq": 0, "limit": 2}).StructuredContent, &first)
	if len(first.Items) != 2 || first.NextCursor != "2" || first.HighWaterSeq == nil || *first.HighWaterSeq != 3 {
		t.Fatalf("first page: %+v", first)
	}
	var last mcp.EventPage
	remarshal(t, call(t, cs, "event_list", map[string]any{"after_seq": 0, "cursor": first.NextCursor}).StructuredContent, &last)
	if len(last.Items) != 1 || last.Items[0]["seq"] != float64(3) || last.NextCursor != "" {
		t.Errorf("last page: %+v", last)
	}
	var h mcp.EventPage
	remarshal(t, call(t, cs, "task_history", map[string]any{"task": "ERG-2"}).StructuredContent, &h)
	if len(h.Items) != 1 || h.Items[0]["action"] != "task.create" || h.HighWaterSeq != nil {
		t.Errorf("task_history: %+v", h)
	}
	if _, ok := h.Items[0]["from_status"]; ok {
		t.Error("an event sent a null (MCP-08)")
	}
}

// TestTaskListByFlag: task_list keeps the tasks with the flag (04#7.2).
func TestTaskListByFlag(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "late", "due_at": "2020-01-01T00:00:00Z"})
	call(t, cs, "task_create", map[string]any{"title": "in time"})
	var got mcp.TaskListPage
	remarshal(t, call(t, cs, "task_list", map[string]any{"flag": []string{"overdue"}}).StructuredContent, &got)
	if len(got.Items) != 1 || got.Items[0]["title"] != "late" {
		t.Errorf("flag overdue listed %v; want the late task only", got.Items)
	}
}

func TestEventToolsRefuseBadPages(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "one"})
	for _, c := range []struct {
		tool string
		args map[string]any
		code string
	}{
		{"event_list", map[string]any{"after_seq": 0, "cursor": "x"}, "validation_failed"},
		{"event_list", map[string]any{"after_seq": 0, "limit": 500}, "validation_failed"},
		{"event_list", map[string]any{"after_seq": 0, "action": "a\x00b"}, "validation_failed"},
		{"task_list", map[string]any{"project": []string{"a", "\x00"}}, "validation_failed"},
		{"event_list", map[string]any{"after_seq": 0, "task": "ERG-9"}, "not_found"},
		{"task_history", map[string]any{"task": "ERG-9"}, "not_found"},
		{"task_history", map[string]any{"task": "ERG-1", "cursor": "x"}, "validation_failed"},
	} {
		if got := toolCode(t, call(t, cs, c.tool, c.args)); got != c.code {
			t.Errorf("%s %v: %q, want %s", c.tool, c.args, got, c.code)
		}
	}
}
