package domain

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"time"
)

// Input is a set of task fields by name, as a caller gives them to task.create or task.update:
// each value of the field's Go type (see Field.Get), or nil to clear the field (OP-6).
type Input map[string]any

// CheckInput validates in for a caller writing as w, against the field table. A field the
// caller may not write is refused with field_not_writable (OP-6), before any value is looked at;
// otherwise every bad value is named in one validation_failed. Fields come in table order.
func CheckInput(in Input, w Writer) error {
	var unknown, locked, invalid []FieldProblem
	for _, name := range slices.Sorted(maps.Keys(in)) {
		if _, ok := FieldNamed(name); !ok {
			unknown = append(unknown, FieldProblem{Field: name, Code: FieldUnknown, Problem: "is not a field of a task"})
		}
	}
	for _, f := range TaskFields() {
		v, given := in[f.Name]
		switch {
		case !given:
		case !f.WritableBy(w):
			locked = append(locked, FieldProblem{Field: f.Name, Code: FieldNotWritable, Problem: "may not be written by this caller"})
		default:
			if p := f.Check(v); p != nil {
				invalid = append(invalid, *p)
			}
		}
	}
	if len(locked) > 0 {
		return &RefusalError{Code: CodeFieldNotWritable, Detail: "a field is set by Ergon or not by this caller", Fields: locked}
	}
	if invalid = append(unknown, invalid...); len(invalid) > 0 {
		return &RefusalError{Code: CodeValidationFailed, Detail: "the task input is not valid", Fields: invalid}
	}
	return nil
}

// SetFields checks in for a caller writing as w, writes it to t, and returns the fields whose
// value changed, in table order. A value equal to the stored one is no change, so an input that
// changes nothing returns none (S-05 criterion 2). On a refusal t is left as it was.
func SetFields(t *Task, in Input, w Writer) ([]string, error) {
	if err := CheckInput(in, w); err != nil {
		return nil, err
	}
	before := *t
	for _, f := range TaskFields() {
		if v, given := in[f.Name]; given {
			f.store(t, v)
		}
	}
	if timesGiven(in) {
		if err := CheckTimes(t); err != nil {
			*t = before
			return nil, err
		}
	}
	return Changed(&before, t), nil
}

// timesGiven says whether in sets due_at or not_before, the only writes CheckTimes judges: a write
// that leaves both alone is not refused for the times the task already holds.
func timesGiven(in Input) bool {
	_, due := in[FieldDueAt]
	_, notBefore := in[FieldNotBefore]
	return due || notBefore
}

// Changed lists the fields whose values differ between before and after, in table order,
// leaving out the meta fields that move with every event.
func Changed(before, after *Task) []string {
	var changed []string
	for _, f := range TaskFields() {
		if !f.Meta && !sameValue(f.Get(before), f.Get(after)) {
			changed = append(changed, f.Name)
		}
	}
	return changed
}

// NextVersion is the version rule (02#4.4, I-10): the version goes up by exactly one when a
// field of the task changed, and not otherwise.
func NextVersion(before, after *Task) int64 {
	if len(Changed(before, after)) == 0 {
		return before.Version
	}
	return before.Version + 1
}

// FieldExpectedVersion names the version a write was based on (OP-5).
const FieldExpectedVersion = "expected_version"

// RequireVersion is 04#5 for the writes that must say which version they were based on: a call
// without it is refused before anything is read, a field problem REST answers as 428
// version_required (W2-22a).
func RequireVersion(expected *int64) error {
	if expected != nil {
		return nil
	}
	return &RefusalError{
		Code: CodeValidationFailed, Detail: "send the version you read as expected_version",
		Fields: []FieldProblem{{Field: FieldExpectedVersion, Code: FieldRequired, Problem: "is required: the task's version as read"}},
	}
}

// IsVersionRequired says whether err is RequireVersion's refusal and nothing else.
func IsVersionRequired(err error) bool {
	r, ok := RefusalOf(err)
	return ok && r.Code == CodeValidationFailed && len(r.Fields) == 1 &&
		r.Fields[0].Field == FieldExpectedVersion && r.Fields[0].Code == FieldRequired
}

// CheckVersion is rule OP-5: when the caller sent an expected version and the stored one
// differs, nothing is written. The refusal carries the stored version; the fields changed since
// are read from the history by the core.
func CheckVersion(stored int64, expected *int64) error {
	if expected == nil || *expected == stored {
		return nil
	}
	return &RefusalError{
		Code: CodeVersionConflict, Version: stored,
		Detail: "the task changed since the version the caller read",
	}
}

func sameValue(a, b any) bool {
	switch x := a.(type) {
	case time.Time:
		y, ok := b.(time.Time)
		return ok && x.Equal(y)
	case []string:
		y, ok := b.([]string)
		return ok && slices.Equal(x, y)
	case json.RawMessage:
		y, ok := b.(json.RawMessage)
		return ok && bytes.Equal(x, y)
	}
	return a == b
}
