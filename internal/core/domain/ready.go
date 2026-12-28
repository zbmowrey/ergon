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

// ApprovalWait distinguishes a decision the owner can make now from a
// requirement on the next claim. A held question belongs to its attempt.
func ApprovalWait(t *Task) bool {
	return t.Status == StatusNeedsOwner && t.StatusReason != nil && *t.StatusReason == ReasonApproval &&
		t.CurrentAttemptID == nil && ApprovalPending(t)
}

// ApprovalLapses is rule AP-3: changing the requirement ends the old
// approval cycle. Even after a claim the task loses its approval
// when its goal, scope, allowed changes or lane change. The core then clears approved_at and
// approved_by, and a ready task goes back to needs_owner (T-25).
// With passkeys on, GuardApproval is stricter.
func ApprovalLapses(t *Task, changed []string) bool {
	if t.ApprovedAt == nil {
		return false
	}
	return slices.ContainsFunc(changed, func(f string) bool {
		return slices.Contains([]string{"goal", "scope", "allowed_changes", "lane", "requires_approval"}, f)
	})
}

// ResetApproval reports whether this edit must clear the approval and gate
// ready work. Enabling starts a fresh cycle even without a previous timestamp.
func ResetApproval(before, after *Task, passkeys bool) (bool, error) {
	changed := Changed(before, after)
	if passkeys {
		return GuardApproval(before, after, changed)
	}
	return (!before.RequiresApproval && after.RequiresApproval) || ApprovalLapses(before, changed), nil
}

// GuardApproval keeps what the owner approved with a passkey what is worked on (02#11.1). It reports
// whether a change from before to t sends the task back to the owner: any change but one of the planning
// fields does, however often the task was claimed. It refuses to drop requires_approval, and any such
// change while someone holds the task, reviews it or waits on it.
func GuardApproval(before, t *Task, changed []string) (bool, error) {
	if before.RequiresApproval && !t.RequiresApproval {
		return false, guarded("requires_approval", "cannot be turned off: only the owner's passkey ends the wait for an approval")
	}
	i := slices.IndexFunc(changed, approvedField)
	switch {
	case !t.RequiresApproval || i < 0:
		return false, nil
	case ApprovalPending(before) && t.CurrentAttemptID == nil && t.Status != StatusInReview:
		return t.Status == StatusReady, nil // ready since before the setting was on
	case slices.Contains([]Status{StatusClaimed, StatusInProgress, StatusNeedsOwner, StatusInReview}, t.Status):
		return false, guarded(changed[i], "is part of what the owner approves: it changes only while nobody works on the task, and then the task needs a new approval")
	}
	return true, nil
}

// approvedField reports whether an approval covers the field f: all but the planning ones, which say when
// and in what order the work is done.
func approvedField(f string) bool {
	return !slices.Contains(strings.Fields("priority ordinal tags effort impact confidence expected_minutes due_at not_before"), f)
}

// ApprovalCovers reports whether one of the changed fields is part of what an approval covers.
func ApprovalCovers(changed []string) bool { return slices.ContainsFunc(changed, approvedField) }

// ApprovedFields names the fields a producer writes and an approval covers, in table order: what the owner
// has to see before signing one.
func ApprovedFields() []string {
	var out []string
	for _, f := range TaskFields() {
		if f.WritableBy(WriterProducer) && approvedField(f.Name) {
			out = append(out, f.Name)
		}
	}
	return out
}

func guarded(field, why string) error {
	p := problems{bad(FieldNotAllowed, why).of(field)}
	return p.refusal("change")
}
