package domain

import "time"

// The soft delete pair (02#13.7, DL-1 to DL-4; owner, PQ-2): an admin hides a closed task from
// every list, board and count, and brings it back as it was. Nothing is removed (DL-4).
const (
	OpTaskDelete  = "task.delete"
	OpTaskRestore = "task.restore"
)

// DeleteTask sets deleted_at on a done or dropped task (DL-1). The status does not change. A task
// already deleted changes nothing (DL-3, E-2), and an open one is refused with invalid_transition,
// so the way out for open work stays task.drop.
func DeleteTask(t Task, now time.Time) (Task, bool, error) {
	switch {
	case t.DeletedAt != nil:
		return t, false, nil
	case t.Status.Open():
		return t, false, &RefusalError{
			Code: CodeInvalidTransition, Status: t.Status, Allowed: AllowedFrom(t.Status),
			Detail: "only a done or dropped task can be deleted; drop open work instead",
		}
	}
	t.DeletedAt = &now
	return t, true, nil
}

// RestoreTask clears deleted_at (DL-3): the task comes back as it was. A live task changes nothing.
func RestoreTask(t Task, _ time.Time) (Task, bool, error) {
	if t.DeletedAt == nil {
		return t, false, nil
	}
	t.DeletedAt = nil
	return t, true, nil
}
