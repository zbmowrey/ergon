package transport

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// DecodeTaskBatch reads task.create_batch's body, the same on REST and MCP (04#6.1, 05#7.1):
// items, each a task's fields by name with local_name, parent and links beside them, and reason.
// Every member it cannot read is named in one validation_failed, by item and field.
func DecodeTaskBatch(raw map[string]json.RawMessage) (ops.TaskBatch, error) {
	var (
		in       ops.TaskBatch
		problems []domain.FieldProblem
	)
	wrong := func(field, kind string) {
		problems = append(problems, domain.FieldProblem{Field: field, Code: domain.FieldWrongType, Problem: "must be " + kind})
	}
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		v := raw[name]
		switch name {
		case domain.BatchItems:
		case fieldReason:
			if json.Unmarshal(v, &in.Reason) != nil {
				wrong(name, "a string")
			}
		default:
			problems = append(problems, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: "is not an argument of task.create_batch"})
		}
	}
	var items []map[string]json.RawMessage
	if b, ok := raw[domain.BatchItems]; ok && json.Unmarshal(b, &items) != nil {
		wrong(domain.BatchItems, "a list of objects")
	}
	for i, item := range items {
		it, more := decodeBatchItem(i, item)
		in.Items = append(in.Items, it)
		problems = append(problems, more...)
	}
	if len(problems) > 0 {
		return ops.TaskBatch{}, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the batch is not valid: nothing was filed", Fields: problems}
	}
	return in, nil
}

// decodeBatchItem reads item i: its own members, then the task's fields by DecodeTaskInput.
func decodeBatchItem(i int, raw map[string]json.RawMessage) (domain.BatchItem, []domain.FieldProblem) {
	var (
		it       domain.BatchItem
		problems []domain.FieldProblem
	)
	member := func(name string, v any, kind string) {
		b, ok := raw[name]
		delete(raw, name)
		if ok && json.Unmarshal(b, v) != nil {
			problems = append(problems, domain.FieldProblem{Field: domain.ItemField(i, name), Code: domain.FieldWrongType, Problem: "must be " + kind})
		}
	}
	member(domain.BatchLocalName, &it.LocalName, "a string")
	member(domain.BatchParent, &it.Parent, "a string: a task's id or key, or @name")
	member(domain.BatchLinks, &it.Links, "a list of {kind, to, note}")
	fields, err := DecodeTaskInput(raw)
	if r, ok := domain.RefusalOf(err); ok {
		for _, f := range r.Fields {
			f.Field = domain.ItemField(i, f.Field)
			problems = append(problems, f)
		}
	}
	it.Fields = fields
	if it.Fields == nil {
		it.Fields = domain.Input{}
	}
	return it, problems
}

// fieldStatus is a task's status member in an answer.
const fieldStatus = "status"

// BatchJSON is task.create_batch's REST answer (04#6.1): each item's local name, id, key and
// status, in input order.
func BatchJSON(created []ops.BatchCreated) map[string]any {
	items := make([]map[string]any, 0, len(created))
	for _, c := range created {
		items = append(items, map[string]any{
			domain.BatchLocalName: c.LocalName, "id": c.Task.ID.String(), "key": c.Task.Key, fieldStatus: string(c.Task.Status),
		})
	}
	return map[string]any{domain.BatchItems: items}
}
