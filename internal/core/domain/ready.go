package domain

import (
	"slices"
	"strings"
)

// ReadyFacts is what the ready rule needs to know that the task's own row does not hold.
type ReadyFacts struct {
	LaneArchived          bool // the task's lane is archived
	HasChildren           bool // the task has at least one child (PC-1)
	OpenBlockingQuestions int
}

// The items of the ready rule that ReadyMissing can list.
const (
	MissingTitle        = "title"
	MissingGoal         = "goal"
	MissingLane         = "lane"
	MissingLaneArchived = "lane_archived"
	MissingOpenQuestion = "open_blocking_question"
)

// ReadyMissing is the ready rule (02#13.2): what keeps t from entering ready, in the rule's
// order, or nothing when it holds. A parent (a task with children, or of type group) needs no
// lane (PC-2). Item 4, a pending approval, is not listed: it sends the task to needs_owner
// instead of refusing it (AP-1; see ApprovalPending).
func ReadyMissing(t *Task, f ReadyFacts) []string {
	var missing []string
	if strings.TrimSpace(t.Title) == "" {
		missing = append(missing, MissingTitle)
	}
	if t.Goal == nil {
		missing = append(missing, MissingGoal)
	}
	if parent := f.HasChildren || t.Type == TypeGroup; !parent {
		switch {
		case t.Lane == nil:
			missing = append(missing, MissingLane)
		case f.LaneArchived:
			missing = append(missing, MissingLaneArchived)
		}
	}
	if f.OpenBlockingQuestions > 0 {
		missing = append(missing, MissingOpenQuestion)
	}
	return missing
}

// ApprovalPending is item 4 of the ready rule: the task needs the owner's approval and has none.
func ApprovalPending(t *Task) bool { return t.RequiresApproval && t.ApprovedAt == nil }

// ApprovalLapses is rule AP-3: an approved task that has never been claimed loses its approval
// when its goal, scope, allowed changes or lane change. The core then clears approved_at and
// approved_by, and a ready task goes back to needs_owner (T-25).
func ApprovalLapses(t *Task, changed []string) bool {
	if t.ApprovedAt == nil || t.AttemptCount > 0 {
		return false
	}
	return slices.ContainsFunc(changed, func(f string) bool {
		return slices.Contains([]string{"goal", "scope", "allowed_changes", "lane"}, f)
	})
}
