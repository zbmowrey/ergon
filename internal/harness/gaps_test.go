package harness_test

import (
	"bufio"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
)

// mcpDoc holds 05#14, the parity table: each operation's MCP tool, or "none" for an intended gap.
const mcpDoc = "../../docs/05-mcp.md"

// TS-6's list of gaps (03#5, FX-35): every operation the catalogue offers on REST and not on MCP
// is one 05#14 lists with no tool, and every operation it offers on both has the tool 05#14
// names. So an operation added to REST alone fails here until 05#14 says it is meant
// (canary PAR-rest-only), and the gaps the catalogue has are the gaps 05#14 lists.
func TestTS6_TheGapsAre05s(t *testing.T) {
	table := parityTable(t)
	var gaps, listed []string
	for _, e := range ops.Catalogue() {
		onAPI, onMCP := slices.Contains(e.Surfaces, domain.SurfaceAPI), slices.Contains(e.Surfaces, domain.SurfaceMCP)
		if !onAPI && !onMCP {
			continue // the dashboard's and the system's own (task.count): neither surface
		}
		tool, ok := table[e.Name]
		if msg := gapProblem(e.Name, onAPI, onMCP, tool, ok); msg != "" {
			t.Error(msg)
		}
		if onAPI && !onMCP {
			gaps = append(gaps, e.Name)
		}
		if ok && tool == "" {
			listed = append(listed, e.Name)
		}
	}
	if !slices.Equal(gaps, listed) {
		t.Errorf("the catalogue's gaps %v are not 05#14's %v", gaps, listed)
	}
}

// gapProblem is what is wrong with an operation's surfaces against its 05#14 row (tool, ok), or "".
func gapProblem(op string, onAPI, onMCP bool, tool string, ok bool) string {
	switch {
	case onMCP && !onAPI:
		return op + " is on MCP and not REST: nothing is on MCP alone (05#9.1)"
	case onAPI && !onMCP && (!ok || tool != ""):
		return op + " is on REST and not MCP, and 05#14 lists no gap for it: add its tool, or its gap to 05#14 (PAR-rest-only)"
	case !ok:
		return op + " is on REST and MCP and 05#14 has no row for it"
	case onMCP && tool != mcp.ToolName(op):
		return op + " is the tool " + mcp.ToolName(op) + "; 05#14 names " + tool
	}
	return ""
}

// parityTable reads 05#14's rows: the operation and its MCP tool, "" where the tool is none.
func parityTable(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(mcpDoc)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out := map[string]string{}
	in := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "## ") {
			in = strings.HasPrefix(line, "## 14. ")
			continue
		}
		cells := strings.Split(line, "|")
		if !in || len(cells) < 4 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
			continue
		}
		op, tool := strings.Trim(strings.TrimSpace(cells[1]), "`"), strings.TrimSpace(cells[2])
		if strings.HasPrefix(tool, "none") {
			tool = ""
		}
		out[op] = strings.Trim(tool, "`")
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatalf("%s: no parity table in section 14", mcpDoc)
	}
	return out
}
