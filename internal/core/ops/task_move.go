package ops

import "github.com/zbmowrey/ergon/internal/core/domain"

// TaskMove is what task.move takes: the task by id or key, where it goes, the version the caller
// read (OP-5, required by 04#5) and the event's reason.
type TaskMove struct {
	Task            string           `json:"task"`
	Move            domain.MoveInput `json:"move"`
	ExpectedVersion *int64           `json:"expected_version,omitempty"`
	Reason          *string          `json:"reason,omitempty"`
}
