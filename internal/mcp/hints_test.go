package mcp_test

import (
	"context"
	"os"
	"regexp"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// hintRow is a write tool's row in the tables of 05#7: its name, who may call it, and its hints.
var hintRow = regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\| [^|]* \\| ([AD](?: I)?) \\|")

// TestWriteHintsAreTheDocs: every write tool publishes the hints its row in 05#7 names (A adds, D
// changes or ends something, I is idempotent), and every such row is a published write (05#5.7).
func TestWriteHintsAreTheDocs(t *testing.T) {
	doc, err := os.ReadFile("../../docs/05-mcp.md")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, m := range hintRow.FindAllStringSubmatch(string(doc), -1) {
		want[m[1]] = m[2]
	}
	list, err := ownerSession(t).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Errorf("%s: openWorldHint is not false", tool.Name)
		}
		if tool.Annotations.ReadOnlyHint {
			continue
		}
		if got := hintLetters(tool.Annotations); got != want[tool.Name] {
			t.Errorf("%s publishes %q, docs/05-mcp.md section 7 says %q", tool.Name, got, want[tool.Name])
		}
		delete(want, tool.Name)
	}
	for name := range want {
		t.Errorf("docs/05-mcp.md section 7 names %s, which is not a published write", name)
	}
}

// hintLetters is a write's hints as the tables of 05#7 write them.
func hintLetters(a *sdk.ToolAnnotations) string {
	letters := "no destructiveHint"
	if a.DestructiveHint != nil {
		letters = map[bool]string{false: "A", true: "D"}[*a.DestructiveHint]
	}
	if a.IdempotentHint {
		letters += " I"
	}
	return letters
}
