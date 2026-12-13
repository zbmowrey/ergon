package mcp_test

import (
	"context"
	"regexp"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
)

// S-09 criterion 1: the catalogue, the API contract file and the MCP tool list name the same
// operations, but for the intended gaps, which the catalogue lists: an operation offered on REST
// and not MCP (the set-up writes and the credentials, MCP-16; 05#14) and the dashboard's own.
func TestS09_AC1_TheCatalogueTheContractFileAndTheToolListAgree(t *testing.T) {
	spec, err := rest.Contract()
	if err != nil {
		t.Fatal(err)
	}
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, tool := range list.Tools {
		tools = append(tools, tool.Name)
	}
	onAPI, onMCP := catalogueOn(t)
	if inFile := operationIDs(spec); !slices.Equal(inFile, onAPI) {
		t.Errorf("openapi.yaml names %v; the catalogue offers %v on REST", inFile, onAPI)
	}
	if slices.Sort(tools); !slices.Equal(tools, onMCP) {
		t.Errorf("tools/list names %v; the catalogue offers %v on MCP", tools, onMCP)
	}
}

// operationIDs is the contract file's operations, sorted, without the contract's own route
// (x-ergon-not-an-operation, 04#6).
func operationIDs(spec []byte) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^ +operationId: (\S+)$`).FindAllSubmatch(spec, -1) {
		if string(m[1]) != "contract.get" {
			out = append(out, string(m[1]))
		}
	}
	slices.Sort(out)
	return out
}

// catalogueOn is the catalogue's operations on REST and its tools on MCP, sorted; an operation on
// MCP and not REST fails, since nothing may exist only on MCP (05#9.1).
func catalogueOn(t *testing.T) (onAPI, onMCP []string) {
	t.Helper()
	for _, e := range ops.Catalogue() {
		api, onTools := slices.Contains(e.Surfaces, domain.SurfaceAPI), slices.Contains(e.Surfaces, domain.SurfaceMCP)
		if api {
			onAPI = append(onAPI, e.Name)
		}
		if onTools {
			onMCP = append(onMCP, mcp.ToolName(e.Name))
		}
		if onTools && !api {
			t.Errorf("%s is on MCP and not REST", e.Name)
		}
	}
	slices.Sort(onAPI)
	slices.Sort(onMCP)
	return onAPI, onMCP
}
