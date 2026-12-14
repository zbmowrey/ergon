package transport

import (
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// argReady is task.reopen's own argument: go on to ready if the ready rule holds (T-24).
const argReady = "ready"

// mustBeString is the problem of a member that must be text.
const mustBeString = "must be a string"

// DecodeTaskClose reads task.close's argument beside the task: the reason, as REST's body and MCP's
// arguments carry it. A member of the wrong type, or one task.close does not take, is the refusal
// validation_failed naming it.
func DecodeTaskClose(task string, body map[string]any) (ops.TaskClose, error) {
	in := ops.TaskClose{Task: task}
	return in, decodeMove(ops.OpTaskClose+" takes reason", body, &in.Reason, nil)
}

// DecodeTaskReopen reads task.reopen's arguments beside the task: ready and the reason.
func DecodeTaskReopen(task string, body map[string]any) (ops.TaskReopen, error) {
	in := ops.TaskReopen{Task: task}
	return in, decodeMove(ops.OpTaskReopen+" takes ready and reason", body, &in.Reason, &in.Ready)
}

// decodeMove reads a move's reason and, where the operation takes it, ready.
func decodeMove(takes string, body map[string]any, reason *(*string), ready *bool) error {
	var bad []domain.FieldProblem
	for name, v := range body {
		s, isText := v.(string)
		b, isBool := v.(bool)
		switch {
		case name == argReady && ready != nil:
			if !isBool && v != nil {
				bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "must be true or false"})
			}
			*ready = b
		case name != fieldReason:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: takes})
		case !isText && v != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
		case isText:
			*reason = &s
		}
	}
	if len(bad) > 0 {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the call is not valid", Fields: bad}
	}
	return nil
}
