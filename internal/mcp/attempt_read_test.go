package mcp_test

import (
	"strings"
	"testing"
)

// attempt_get and attempt_list refuse what is not valid as tool errors (W4-05).
func TestAttemptReadsRefuseBadArguments(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]map[string]any{
		"attempt_list limit too long": {"limit": 500},
		"attempt_list bad state":      {"state": []string{"stuck"}},
		"attempt_list unknown task":   {"task": []string{"ERG-9"}},
		"attempt_get bad id":          {"attempt": "x"},
	} {
		tool, _, _ := strings.Cut(name, " ")
		if res := call(t, cs, tool, args); !res.IsError {
			t.Errorf("%s: not a tool error: %v", name, res.StructuredContent)
		}
	}
	if res := call(t, cs, "attempt_list", map[string]any{}); res.IsError {
		t.Errorf("attempt_list of nothing is an empty page, got %v", res.StructuredContent)
	}
}
