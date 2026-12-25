package transport

import (
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// DecodeTaskUnready reads task.unready's arguments beside the task: the reason and force.
func DecodeTaskUnready(task string, body map[string]any) (ops.TaskUnready, error) {
	in := ops.TaskUnready{Task: task}
	return in, decodeMove(ops.OpTaskUnready+" takes reason and force", body, &in.Reason, map[string]*bool{argForce: &in.Force})
}

// decodeForce reads force: true or false.
func decodeForce(v any, into *bool) []domain.FieldProblem { return decodeFlag(argForce, v, into) }

// decodeFlag reads the argument name: true or false.
func decodeFlag(name string, v any, into *bool) []domain.FieldProblem {
	b, isBool := v.(bool)
	if !isBool && v != nil {
		return []domain.FieldProblem{{Field: name, Code: domain.FieldWrongType, Problem: mustBeBool}}
	}
	*into = b
	return nil
}

// DecodeTaskUnblock reads task.unblock's argument beside the task: the reason.
func DecodeTaskUnblock(task string, body map[string]any) (ops.TaskUnblock, error) {
	in := ops.TaskUnblock{Task: task}
	return in, decodeMove(ops.OpTaskUnblock+" takes reason", body, &in.Reason, nil)
}

// DecodeTaskBlock reads task.block's arguments beside the task: reason, reason_code and
// blocked_on, each text, and force.
func DecodeTaskBlock(task string, body map[string]any) (ops.TaskBlock, error) {
	in := ops.TaskBlock{Task: task}
	into := map[string]**string{fieldReason: &in.Reason, "reason_code": &in.ReasonCode, "blocked_on": &in.BlockedOn}
	var bad []domain.FieldProblem
	for name, v := range body {
		s, isText := v.(string)
		p, known := into[name]
		switch {
		case name == argForce:
			bad = append(bad, decodeForce(v, &in.Force)...)
		case !known:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: ops.OpTaskBlock + " takes reason, reason_code, blocked_on and force"})
		case !isText && v != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
		case isText:
			*p = &s
		}
	}
	if len(bad) > 0 {
		return in, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: callNotValid, Fields: bad}
	}
	return in, nil
}
