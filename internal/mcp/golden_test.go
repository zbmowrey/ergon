package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
)

// goldenPath is the MCP contract: the tools/list answer for the full capability set (05#16, D6).
const goldenPath = "testdata/tools_list.golden.jsonl"

// TestToolsListIsTheGolden: the tools/list answer equals the golden file, so a change to a tool's
// name, schema, annotations or description shows in review (05#16). The file is written only by
// hand (`just contract`, which sets ERGON_WRITE_GOLDEN), never in CI (T5).
func TestToolsListIsTheGolden(t *testing.T) {
	got := toolsList(t)
	if os.Getenv("ERGON_WRITE_GOLDEN") == "1" {
		if err := os.WriteFile(goldenPath, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("tools/list differs from %s: run just contract and review the diff", goldenPath)
	}
}

// TestToolsListIsWithinItsBudget: the serialized tools/list for the full set is within 80 KB
// (05#9.1), so the schemas an agent carries stay a number a test checks. The budget is friction, not
// a stop (decision W2-24d): near it, trim first; if trims cannot keep it under, raise it with headroom.
func TestToolsListIsWithinItsBudget(t *testing.T) {
	if n := len(toolsList(t)); n > 80<<10 {
		t.Errorf("tools/list is %d bytes, over the 80 KB budget of 05#9.1", n)
	}
}

func toolsList(t *testing.T) []byte {
	t.Helper()
	list, err := ownerSession(t).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// One tool a line: a change shows as the line of the tool it changes.
	var out bytes.Buffer
	for _, tool := range list.Tools {
		b, err := json.Marshal(tool)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(b, '\n'))
	}
	return out.Bytes()
}
