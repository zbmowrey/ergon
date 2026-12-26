package mcp_test

import (
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// sample is a value the schema takes.
func sample(s *jsonschema.Schema) any {
	kind := s.Type
	if i := slices.IndexFunc(s.Types, func(t string) bool { return t != "null" }); i >= 0 {
		kind = s.Types[i]
	}
	switch {
	case len(s.Enum) > 0:
		return s.Enum[0]
	case s.Format == "date-time":
		return "2027-01-02T03:04:05Z"
	case kind == "integer":
		return 1
	case kind == "boolean":
		return true
	case kind == "array":
		return []any{sample(s.Items)}
	case kind == "object":
		return map[string]any{}
	}
	return "x"
}

// TestEveryFieldABatchItemSchemaNamesIsAccepted: what task_create_batch offers on an item, it
// takes. Each name goes in alone, beside what an item must have, and the batch files.
func TestEveryFieldABatchItemSchemaNamesIsAccepted(t *testing.T) {
	op, ok := contract.OperationNamed(ops.OpTaskCreateBatch)
	if !ok {
		t.Fatal("task.create_batch has no contract")
	}
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	var parent mcp.TaskCreated
	remarshal(t, call(t, cs, "task_create", map[string]any{"title": "Parent"}).StructuredContent, &parent)
	// The names whose value must point at something that exists.
	values := map[string]any{
		"parent_id":        parent.Task.ID,
		domain.BatchParent: parent.Task.Key,
		domain.BatchLinks:  []any{map[string]any{"kind": "related_to", "to": parent.Task.Key}},
		"lane":             "any",
		"agent_kind":       "test",
	}
	for name, s := range op.Args(domain.SurfaceMCP).Properties[domain.BatchItems].Items.Properties {
		item := map[string]any{domain.BatchLocalName: "a", "title": "A"}
		if v, ok := values[name]; ok {
			item[name] = v
		} else if _, set := item[name]; !set {
			item[name] = sample(s)
		}
		if res := call(t, cs, "task_create_batch", map[string]any{"items": []any{item}}); res.IsError {
			t.Errorf("the item schema names %s and the call refuses it: %v", name, res.StructuredContent)
		}
	}
}
