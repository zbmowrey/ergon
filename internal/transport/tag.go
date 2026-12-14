package transport

import (
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// DecodeTaskTag reads task.tag's and task.untag's arguments: the tag names from the member list
// (REST's names, MCP's tags; decision W2-27c) and the reason. A member of the wrong type, or one
// the operation does not take, is the refusal validation_failed naming it.
func DecodeTaskTag(op, task, list string, args map[string]any) (ops.TaskTagInput, error) {
	in := ops.TaskTagInput{Task: task}
	var bad []domain.FieldProblem
	wrong := func(name, problem string) {
		bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: problem})
	}
	for name, v := range args {
		switch name {
		case list:
			var ok bool
			if in.Names, ok = stringList(v); !ok {
				wrong(name, "must be a list of tag names")
			}
		case fieldReason:
			s, ok := v.(string)
			if !ok && v != nil {
				wrong(name, "must be a string")
			}
			if ok {
				in.Reason = &s
			}
		default:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: op + " takes " + list + " and reason"})
		}
	}
	if len(bad) > 0 {
		return in, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the call is not valid", Fields: bad}
	}
	return in, nil
}

// stringList is a JSON list of strings, never nil, and whether v was one.
func stringList(v any) ([]string, bool) {
	words, ok := v.([]any)
	out := make([]string, 0, len(words))
	for _, w := range words {
		s, isText := w.(string)
		ok = ok && isText
		out = append(out, s)
	}
	return out, ok
}
