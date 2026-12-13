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
	Field   string `json:"field"`
	Problem string `json:"problem"`
}

// RefusalError is an operation's answer when it will not do what was asked (rule PL-5). It is a
// value: each adapter maps it to its own form. Any other error is an internal error.
type RefusalError struct {
	Code   Code           `json:"code"`
	Detail string         `json:"detail"`
	Fields []FieldProblem `json:"fields,omitempty"`
	// Limit and Max name the limit a limit_exceeded refusal hit and its value.
	Limit string `json:"limit,omitempty"`
	Max   int64  `json:"max,omitempty"`
	// Status and Allowed: an invalid_transition names the task's status and the operations
	// allowed from it.
	Status  Status   `json:"status,omitempty"`
	Allowed []string `json:"allowed,omitempty"`
	// Missing lists what the ready rule lacks, for not_ready (02#13.2).
	Missing []string `json:"missing,omitempty"`
	// Version is the stored version, for version_conflict (OP-5).
	Version int64 `json:"version,omitempty"`
}

// FileMax is rule AT-1's limit on one file: 25 MB, in bytes of 10^6 (the docs write MiB where
// they mean 2^20). attachment.upload (phase 3) enforces it.
const FileMax int64 = 25_000_000

// LimitFile names AT-1's limit in a limit_exceeded refusal.
const LimitFile = "file"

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
