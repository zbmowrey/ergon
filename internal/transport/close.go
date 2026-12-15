package transport

import (
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// argReady is task.reopen's own argument: go on to ready if the ready rule holds (T-24).
const argReady = "ready"

// mustBeString is the problem of a member that must be text; mustBeBool of one that is true or false.
const (
	mustBeString = "must be a string"
	mustBeBool   = "must be true or false"
)

// DecodeTaskClose reads task.close's arguments beside the task: the reason and force, as REST's body
// and MCP's arguments carry them. A member of the wrong type, or one task.close does not take, is
// the refusal validation_failed naming it.
func DecodeTaskClose(task string, body map[string]any) (ops.TaskClose, error) {
	in := ops.TaskClose{Task: task}
	return in, decodeMove(ops.OpTaskClose+" takes reason and force", body, &in.Reason, map[string]*bool{argForce: &in.Force})
}

// DecodeTaskReopen reads task.reopen's arguments beside the task: ready and the reason.
func DecodeTaskReopen(task string, body map[string]any) (ops.TaskReopen, error) {
	in := ops.TaskReopen{Task: task}
	return in, decodeMove(ops.OpTaskReopen+" takes ready and reason", body, &in.Reason, map[string]*bool{argReady: &in.Ready})
}

// DecodeTaskDeletion reads task.delete's or task.restore's one argument beside the task: the reason.
func DecodeTaskDeletion(op string) func(string, map[string]any) (ops.TaskDeletion, error) {
	return func(task string, body map[string]any) (ops.TaskDeletion, error) {
		in := ops.TaskDeletion{Task: task}
		return in, decodeMove(op+" takes reason", body, &in.Reason, nil)
	}
}

// argForce is the argument that takes a held task from its holder (F-1).
const argForce = "force"

// decodeMove reads a move's reason and the flags the operation takes (ready, force).
func decodeMove(takes string, body map[string]any, reason *(*string), flags map[string]*bool) error {
	var bad []domain.FieldProblem
	for name, v := range body {
		s, isText := v.(string)
		b, isBool := v.(bool)
		flag, isFlag := flags[name]
		switch {
		case isFlag:
			if !isBool && v != nil {
				bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeBool})
			}
			*flag = b
		case name != fieldReason:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: takes})
		case !isText && v != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
		case isText:
			*reason = &s
		}
	}
	if len(bad) > 0 {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: callNotValid, Fields: bad}
	}
	return nil
}
