package mcp_test

import "testing"

// The adapter reads a tool's arguments and the core checks them (PL-5): an argument of the wrong
// JSON type or with a name the tool does not have is validation_failed naming it, never the SDK's
// own error.
func TestBadArgumentsAreRefusedWithFieldCodes(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args        map[string]any
		field, code string
	}{
		{map[string]any{"task": 5}, "task", "wrong_type"},
		{map[string]any{"task": "ERG-1", "colour": "full"}, "colour", "unknown_field"},
	} {
		te, fields := fieldsOf(t, call(t, cs, "task_get", c.args))
		if te.Code != "validation_failed" || fields[c.field]["code"] != c.code {
			t.Errorf("task_get %v: %+v, want validation_failed with %s %s", c.args, te, c.field, c.code)
		}
	}
}
