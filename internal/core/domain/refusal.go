package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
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

// FieldCode says which rule one field breaks (S-07 criterion 2): the code of an entry of REST's
// errors and of MCP's fields, so a client can act on it without reading the sentence.
type FieldCode string

// The field codes, the same on every surface.
const (
	// FieldRequired: a value is needed and none was given, or null was sent where none is allowed.
	FieldRequired FieldCode = "required"
	// FieldWrongType: the JSON type is not the field's.
	FieldWrongType FieldCode = "wrong_type"
	// FieldTooLong: over a size limit, in characters, bytes or members; Max names the limit.
	FieldTooLong FieldCode = "too_long"
	// FieldOutOfRange: a number outside its range, or a time before the one it may not precede.
	FieldOutOfRange FieldCode = "out_of_range"
	// FieldNotAllowed: a value outside the field's enum or the values allowed here.
	FieldNotAllowed FieldCode = "not_allowed"
	// FieldMalformed: a text that breaks its form: empty, not one line, not UTF-8, not a slug.
	FieldMalformed FieldCode = "malformed"
	// FieldUnknown: no such field in this input.
	FieldUnknown FieldCode = "unknown_field"
	// FieldNotWritable: the field is set by Ergon, or not by this caller (OP-6).
	FieldNotWritable FieldCode = "not_writable"
	// FieldNoSuchRow: the value names a row that is not there or cannot be used.
	FieldNoSuchRow FieldCode = "no_such_row"
	// FieldTaken: the value is already another row's.
	FieldTaken FieldCode = "taken"
)

// FieldCodes returns every field code.
func FieldCodes() []FieldCode {
	return []FieldCode{
		FieldRequired, FieldWrongType, FieldTooLong, FieldOutOfRange, FieldNotAllowed, FieldMalformed,
		FieldUnknown, FieldNotWritable, FieldNoSuchRow, FieldTaken,
	}
}

// FieldProblem names one field of an input, the rule it breaks and what is wrong with it.
type FieldProblem struct {
	Field   string    `json:"field"`
	Code    FieldCode `json:"code"`
	Problem string    `json:"problem"`
	// Max is the limit a too_long field is over (S-08 criterion 1).
	Max int64 `json:"max,omitempty"`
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
	// Version is zero for decisions requiring fresh review. Otherwise it is
	// the stored version for version_conflict (OP-5), and ChangedFields the task's
	// fields changed since the version the caller sent, in table order (04#5).
	Version       int64    `json:"version,omitempty"`
	ChangedFields []string `json:"changed_fields,omitempty"`
	// Capability is the one a forbidden call lacks (16.4: "Names it").
	Capability Capability `json:"capability,omitempty"`
	// Entity is the kind of row a not_found looked for (04#10).
	Entity Entity `json:"entity,omitempty"`
	// Cycle is the loop a cycle refusal names, as task keys in order (LK-2, 04#10).
	Cycle []string `json:"cycle,omitempty"`
	// Existing is the id of the row a duplicate refusal found (04#10: "use the existing row").
	Existing string `json:"existing,omitempty"`
	// Closest are the keys of the live tasks nearest an unknown task key, for task.get's not_found
	// (P-20 criterion 2).
	Closest []string `json:"closest,omitempty"`
	// Holder, Attempt and LeaseExpiresAt: a task_held names who holds the task (a handle), the open
	// attempt and its lease expiry (F-1, CL-3).
	Holder         string     `json:"holder,omitempty"`
	Attempt        string     `json:"attempt,omitempty"`
	LeaseExpiresAt *time.Time `json:"lease_expires_at,omitempty"`
	// Outcome, EndedBy, EndedAt, EndNote and CurrentHolder: an attempt_ended says how the attempt
	// ended, by whom, when, why, and who holds the task now (CL-9).
	Outcome       string     `json:"outcome,omitempty"`
	EndedBy       string     `json:"ended_by,omitempty"`
	EndedAt       *time.Time `json:"ended_at,omitempty"`
	EndNote       *string    `json:"end_note,omitempty"`
	CurrentHolder string     `json:"current_holder,omitempty"`
	// NotEligibleBecause lists why a task cannot be claimed, for not_eligible (CL-3, 02#15).
	NotEligibleBecause []string `json:"not_eligible_because,omitempty"`
	// HeldReason is an actor_held refusal's reason: why the worker is held (C-18).
	HeldReason string `json:"held_reason,omitempty"`
	// State is a question_closed question's state: answered or withdrawn (04#10, Q-6).
	State string `json:"state,omitempty"`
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
