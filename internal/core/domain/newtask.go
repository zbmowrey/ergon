package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// CheckNewTask validates the input of a new task for a caller writing as w: CheckInput, and then
// every required field that has no default must be given.
func CheckNewTask(in Input, w Writer) error {
	if err := CheckInput(in, w); err != nil {
		return err
	}
	var missing []FieldProblem
	for _, f := range TaskFields() {
		if _, given := in[f.Name]; !given && f.Null == NullNever && f.Default == nil && f.WritableBy(w) {
			missing = append(missing, FieldProblem{Field: f.Name, Code: FieldRequired, Problem: "is required"})
		}
	}
	if len(missing) > 0 {
		return &RefusalError{Code: CodeValidationFailed, Detail: "the task input is not valid", Fields: missing}
	}
	return nil
}

// Filing is what Ergon gives a new task that its caller does not: its id, its number and the
// actor who files it.
type Filing struct {
	ID     uuid.UUID
	Number int64
	By     uuid.UUID
}

// NewTask files a task by T-01: every field takes its default from the field table, then the
// input a caller writing as w gave, which must hold every required field with no default; id,
// number and created_by come from f, the status is inbox, the version 1, and created_at,
// updated_at, last_activity_at and status_changed_at are now. The ordinal is the core's to set (it needs the band's last one), and the key is derived.
func NewTask(f Filing, in Input, w Writer, now time.Time) (Task, error) {
	if err := CheckNewTask(in, w); err != nil {
		return Task{}, err
	}
	t := Task{ID: f.ID, Number: f.Number, CreatedBy: f.By, Tags: []string{}, Custom: json.RawMessage("{}")}
	for _, f := range TaskFields() {
		if f.Default != nil {
			f.store(&t, f.Default)
		}
	}
	if _, err := SetFields(&t, in, w); err != nil {
		return Task{}, err
	}
	step, err := Transit(&t, Move{Op: OpTaskCreate})
	if err != nil {
		return Task{}, err
	}
	ApplyStep(&t, step, now)
	now = StorageTime(now)
	t.Version, t.CreatedAt, t.UpdatedAt, t.LastActivityAt = 1, now, now, now
	return t, nil
}
