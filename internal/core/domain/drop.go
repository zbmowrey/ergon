package domain

import "github.com/google/uuid"

// The names of task.drop's own arguments (02#16.2, 05#7.2).
const (
	fieldResolution = "resolution"
	fieldOtherTask  = "other_task"
	fieldReason     = "reason"
)

// DropInput is what task.drop takes beside the task and the reason (T-22): the resolution and, for
// duplicate and superseded, the other task by id or key.
type DropInput struct {
	Resolution Resolution `json:"resolution"`
	OtherTask  *string    `json:"other_task,omitempty"`
}

// CheckDrop is the pure validation of task.drop's input (T-22, P-18 criterion 2): a resolution
// other than completed, the other task named for duplicate and superseded and only for them, and
// a reason, which a drop requires (E-4).
func CheckDrop(in DropInput, reason *string) error {
	var p problems
	named := in.OtherTask != nil
	switch in.Resolution {
	case ResolutionDuplicate, ResolutionSuperseded:
		if !named || *in.OtherTask == "" {
			p.add(fieldOtherTask, bad(FieldRequired, "is required for duplicate and superseded: the other task's id or key"))
		}
	case ResolutionWontDo, ResolutionObsolete:
		if named {
			p.add(fieldOtherTask, bad(FieldNotAllowed, "names the other task of duplicate and superseded only"))
		}
	case "":
		p.add(fieldResolution, bad(FieldRequired, "is required"))
	case ResolutionCompleted:
		p.add(fieldResolution, notDropResolution())
	default:
		p.add(fieldResolution, notDropResolution())
	}
	if reason == nil {
		p.add(fieldReason, bad(FieldRequired, "is required: why the task will not be worked"))
	}
	if err := p.refusal("drop"); err != nil {
		return err
	}
	return CheckReason(reason)
}

func notDropResolution() issue {
	return bad(FieldNotAllowed, "must be wont_do, duplicate, superseded or obsolete")
}

// DropLink is the link a drop makes (02#7): the dropped task is duplicate_of the other, or the
// other supersedes it. ok is false for a resolution that names no other task.
func DropLink(r Resolution, dropped, other uuid.UUID) (Link, bool) {
	switch r {
	case ResolutionDuplicate:
		return Link{From: dropped, To: other, Kind: LinkDuplicateOf}, true
	case ResolutionSuperseded:
		return Link{From: other, To: dropped, Kind: LinkSupersedes}, true
	case ResolutionCompleted, ResolutionWontDo, ResolutionObsolete:
	}
	return Link{}, false
}

// CheckDropOther is LK-1 for the drop's link: the other task is not the dropped one.
func CheckDropOther(dropped, other uuid.UUID) error {
	if dropped != other {
		return nil
	}
	p := problems{bad(FieldNotAllowed, "names the task being dropped: a task cannot duplicate or supersede itself (LK-1)").of(fieldOtherTask)}
	return p.refusal("drop")
}

// DropOtherCascaded refuses a cascade whose other task is one it would drop too: the work the drop
// points at would be gone with it.
func DropOtherCascaded() error {
	p := problems{bad(FieldNotAllowed, "names an open task below the one being dropped, which cascade drops too").of(fieldOtherTask)}
	return p.refusal("drop")
}
