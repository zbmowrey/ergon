package domain

import "time"

// FieldDueAt and FieldNotBefore are the two times a Producer sets on a task (02#4.9, P-21).
const (
	FieldDueAt     = "due_at"
	FieldNotBefore = "not_before"
)

// timeProblem refuses a time whose year in UTC, as it is stored, is outside 0 to 9999: it has no
// RFC 3339 form, so nothing could answer with it (ERG-1811).
func timeProblem(t time.Time) issue {
	if y := t.UTC().Year(); y < 0 || y > 9999 {
		return bad(FieldOutOfRange, "must be in the years 0000 to 9999 in UTC")
	}
	return issue{}
}

// CheckTimes is P-21 criterion 2: a task's due time is never before its not-before time. Equal
// times are allowed; a task with either time null passes. The refusal names due_at.
func CheckTimes(t *Task) error {
	if t.DueAt == nil || t.NotBefore == nil || !t.DueAt.Before(*t.NotBefore) {
		return nil
	}
	return &RefusalError{
		Code: CodeValidationFailed, Detail: "the due time is before the not-before time",
		Fields: []FieldProblem{{Field: FieldDueAt, Code: FieldOutOfRange, Problem: "is before not_before: a task is never due before it may start"}},
	}
}
