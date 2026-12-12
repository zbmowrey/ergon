package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Code names a refusal (docs/02-domain-model.md section 16.4).
type Code string

// The named refusals of 16.4, in its order.
const (
	CodeValidationFailed    Code = "validation_failed"
	CodeFieldNotWritable    Code = "field_not_writable"
	CodeNotFound            Code = "not_found"
	CodeForbidden           Code = "forbidden"
	CodeVersionConflict     Code = "version_conflict"
	CodeIdempotencyConflict Code = "idempotency_conflict"
	CodeInvalidTransition   Code = "invalid_transition"
	CodeNotReady            Code = "not_ready"
	CodeNotEligible         Code = "not_eligible"
	CodeTaskHeld            Code = "task_held"
	CodeAttemptEnded        Code = "attempt_ended"
	CodeActorHeld           Code = "actor_held"
	CodeEvidenceRequired    Code = "evidence_required"
	CodeOpenChildren        Code = "open_children"
	CodeCycle               Code = "cycle"
	CodeDuplicate           Code = "duplicate"
	CodeQuestionClosed      Code = "question_closed"
	CodeLimitExceeded       Code = "limit_exceeded"
)

// Codes returns every code of 16.4, in its order: the list the adapters' mappings are checked
// against (W2-15).
func Codes() []Code {
	return []Code{
		CodeValidationFailed, CodeFieldNotWritable, CodeNotFound, CodeForbidden, CodeVersionConflict,
		CodeIdempotencyConflict, CodeInvalidTransition, CodeNotReady, CodeNotEligible, CodeTaskHeld,
		CodeAttemptEnded, CodeActorHeld, CodeEvidenceRequired, CodeOpenChildren, CodeCycle,
		CodeDuplicate, CodeQuestionClosed, CodeLimitExceeded,
	}
}

// FieldProblem names one field of an input and what is wrong with it.
type FieldProblem struct {
	Field   string
	Problem string
}

// RefusalError is an operation's answer when it will not do what was asked (rule PL-5). It is a
// value: each adapter maps it to its own form. Any other error is an internal error.
type RefusalError struct {
	Code   Code
	Detail string
	Fields []FieldProblem
	// Limit and Max name the limit a limit_exceeded refusal hit and its value.
	Limit string
	Max   int64
	// Status and Allowed: an invalid_transition names the task's status and the operations
	// allowed from it.
	Status  Status
	Allowed []string
	// Missing lists what the ready rule lacks, for not_ready (02#13.2).
	Missing []string
	// Version is the stored version, for version_conflict (OP-5).
	Version int64
}

// LimitExceeded is the refusal for a value over one of the limits of 02#18.
func LimitExceeded(limit string, maxValue int64, detail string) *RefusalError {
	return &RefusalError{Code: CodeLimitExceeded, Detail: detail, Limit: limit, Max: maxValue}
}

func (r *RefusalError) Error() string {
	if len(r.Fields) == 0 {
		return fmt.Sprintf("%s: %s", r.Code, r.Detail)
	}
	parts := make([]string, 0, len(r.Fields))
	for _, f := range r.Fields {
		parts = append(parts, f.Field+": "+f.Problem)
	}
	return fmt.Sprintf("%s: %s (%s)", r.Code, r.Detail, strings.Join(parts, "; "))
}

// RefusalOf returns the refusal err carries, if it carries one.
func RefusalOf(err error) (*RefusalError, bool) {
	return errors.AsType[*RefusalError](err)
}
