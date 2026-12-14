package transport

import (
	"encoding/json"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// DecodeTaskUpdate reads task.update's arguments from JSON by name, the same on REST (the body
// with the path's task) and MCP (the tool's arguments): the task's fields, and beside them
// expected_version, reason and on_behalf_of, which it returns for the caller record (A-3).
func DecodeTaskUpdate(task string, raw map[string]json.RawMessage) (ops.TaskUpdate, string, error) {
	in := ops.TaskUpdate{Task: task}
	var onBehalfOf *string
	for name, into := range map[string]any{"expected_version": &in.ExpectedVersion, "reason": &in.Reason, fieldOnBehalfOf: &onBehalfOf} {
		b, ok := raw[name]
		if !ok {
			continue
		}
		delete(raw, name)
		if json.Unmarshal(b, into) != nil {
			return in, "", &domain.RefusalError{
				Code: domain.CodeValidationFailed, Detail: "the arguments are not valid",
				Fields: []domain.FieldProblem{{Field: name, Code: domain.FieldWrongType, Problem: "is not of its type"}},
			}
		}
	}
	fields, err := DecodeTaskInput(raw)
	in.Fields = fields
	if onBehalfOf == nil {
		return in, "", err
	}
	return in, *onBehalfOf, err
}
