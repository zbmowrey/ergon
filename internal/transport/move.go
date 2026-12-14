package transport

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// DecodeTaskMove reads task.move's arguments beside the task: one of before, after, top and
// bottom, expected_version and reason, as REST's body and MCP's arguments carry them. A member of
// the wrong type, or one task.move does not take, is the refusal validation_failed naming it.
func DecodeTaskMove(task string, raw map[string]json.RawMessage) (ops.TaskMove, error) {
	in := ops.TaskMove{Task: task}
	into := map[string]any{
		"before": &in.Move.Before, "after": &in.Move.After, "top": &in.Move.Top, "bottom": &in.Move.Bottom,
		domain.FieldExpectedVersion: &in.ExpectedVersion, fieldReason: &in.Reason,
	}
	var bad []domain.FieldProblem
	for name, b := range raw {
		dst, ok := into[name]
		switch {
		case !ok:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: "task.move takes before, after, top, bottom, expected_version and reason"})
		case json.Unmarshal(b, dst) != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "is not of its type"})
		}
	}
	if len(bad) > 0 {
		slices.SortFunc(bad, func(a, b domain.FieldProblem) int { return strings.Compare(a.Field, b.Field) })
		return in, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the move is not valid", Fields: bad}
	}
	return in, nil
}
