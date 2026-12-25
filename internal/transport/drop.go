package transport

import (
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The names of task.drop's own arguments.
const (
	argResolution = "resolution"
	argOtherTask  = "other_task"
	argCascade    = "cascade"
)

// DecodeTaskDrop reads task.drop's arguments beside the task: resolution, other_task, reason, force and
// cascade, as REST's body and MCP's arguments carry them. A member of the wrong type, or one task.drop does not
// take, is the refusal validation_failed naming it.
func DecodeTaskDrop(task string, body map[string]any) (ops.TaskDrop, error) {
	in := ops.TaskDrop{Task: task}
	var bad []domain.FieldProblem
	for name, v := range body {
		s, ok := v.(string)
		switch {
		case name == argForce:
			bad = append(bad, decodeForce(v, &in.Force)...)
		case name == argCascade:
			bad = append(bad, decodeFlag(name, v, &in.Cascade)...)
		case name != argResolution && name != argOtherTask && name != fieldReason:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: "task.drop takes resolution, other_task, reason, force and cascade"})
		case !ok && v != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
		case !ok:
		case name == argResolution:
			in.Drop.Resolution = domain.Resolution(s)
		case name == argOtherTask:
			in.Drop.OtherTask = &s
		default:
			in.Reason = &s
		}
	}
	if len(bad) > 0 {
		return in, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the drop is not valid", Fields: bad}
	}
	return in, nil
}
