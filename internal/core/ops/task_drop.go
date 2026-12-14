package ops

import "github.com/zbmowrey/ergon/internal/core/domain"

// TaskDrop is what task.drop takes: the task by id or key, the resolution with the other task for
// duplicate and superseded, and the reason, which a drop requires (E-4). cascade and force come
// with the tasks that build parents' cascades and claims (decision W2-36a).
type TaskDrop struct {
	Task   string           `json:"task"`
	Drop   domain.DropInput `json:"drop"`
	Reason *string          `json:"reason,omitempty"`
}
