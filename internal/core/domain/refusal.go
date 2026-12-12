package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Code names a refusal (docs/02-domain-model.md section 16.4). Phase 1 uses four of them.
type Code string

// The refusal codes the walking skeleton can return. Phase 2 adds the rest of 16.4.
const (
	CodeValidationFailed Code = "validation_failed"
	CodeNotFound         Code = "not_found"
	CodeForbidden        Code = "forbidden"
	CodeLimitExceeded    Code = "limit_exceeded"
)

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
