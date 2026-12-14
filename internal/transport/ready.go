package transport

import (
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Names and words the decoders share.
const (
	fieldNote       = "note"
	fieldOnBehalfOf = "on_behalf_of"
	callNotValid    = "the call is not valid"
)

// DecodeTaskReady reads task.ready's argument beside the task: the reason, as REST's body and MCP's
// arguments carry it.
func DecodeTaskReady(task string, body map[string]any) (ops.TaskReady, error) {
	in := ops.TaskReady{Task: task}
	return in, decodeMove(ops.OpTaskReady+" takes reason", body, &in.Reason, nil)
}

// DecodeTaskDecideApproval reads task.decide_approval's arguments beside the task: decision, note
// and reason, and on_behalf_of, which it returns for the caller record (A-3). Each must be text.
func DecodeTaskDecideApproval(task string, body map[string]any) (ops.TaskDecideApproval, string, error) {
	in := ops.TaskDecideApproval{Task: task}
	var onBehalfOf *string
	into := map[string]**string{fieldNote: &in.Note, fieldReason: &in.Reason, fieldOnBehalfOf: &onBehalfOf}
	var bad []domain.FieldProblem
	for name, v := range body {
		s, isText := v.(string)
		p, known := into[name]
		switch {
		case name == "decision" && isText:
			in.Decision = s
		case !known && name != "decision":
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: ops.OpTaskDecideApproval + " takes decision, note, reason and on_behalf_of"})
		case !isText && v != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
		case isText:
			*p = &s
		}
	}
	if len(bad) > 0 {
		return in, "", &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: callNotValid, Fields: bad}
	}
	if onBehalfOf == nil {
		return in, "", nil
	}
	return in, *onBehalfOf, nil
}
