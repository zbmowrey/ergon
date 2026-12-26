package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// contractBefore is the contract as this package loads, before any test has started a server: read
// later, it would already hold a write that each start repeats.
var contractBefore = statedContract()

// TestServingToolsLeavesTheContractAlone: the tools are registered with the contract's own schemas,
// not copies (ERG-2373), so neither a start nor a tools/list may change them.
func TestServingToolsLeavesTheContractAlone(t *testing.T) {
	t.Parallel()
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs.ListTools(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if statedContract() != contractBefore {
		t.Error("serving the tools changed the contract's schemas")
	}
}

func statedContract() string {
	var all []any
	for _, o := range contract.Operations() {
		all = append(all, o.Name, o.Args(domain.SurfaceMCP), o.Args(domain.SurfaceAPI), o.Result, o.Tool)
	}
	b, err := json.Marshal(all)
	if err != nil {
		panic(err)
	}
	return string(b)
}
