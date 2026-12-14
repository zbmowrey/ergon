package domain

import "github.com/google/uuid"

// The names of task.move's own arguments (04#6.1, 05#7.2).
const (
	fieldBefore = "before"
	fieldAfter  = "after"
	fieldTop    = "top"
	fieldBottom = "bottom"
)

// MoveInput is where task.move puts a task (OR-2): just before or just after another task, by id
// or key, or at the top or the bottom of a priority band. Exactly one is set.
type MoveInput struct {
	Before *string   `json:"before,omitempty"`
	After  *string   `json:"after,omitempty"`
	Top    *Priority `json:"top,omitempty"`
	Bottom *Priority `json:"bottom,omitempty"`
}

// CheckMove is the pure validation of task.move's place: exactly one of before, after, top and
// bottom, a task named by a non-empty reference, a band that is a priority.
func CheckMove(in MoveInput) error {
	var p problems
	sent := []string{}
	for _, ref := range []struct {
		name string
		to   *string
	}{{fieldBefore, in.Before}, {fieldAfter, in.After}} {
		if ref.to != nil {
			sent = append(sent, ref.name)
			if *ref.to == "" {
				p.add(ref.name, bad(FieldRequired, "is the other task's id or key"))
			}
		}
	}
	for _, band := range []struct {
		name string
		to   *Priority
	}{{fieldTop, in.Top}, {fieldBottom, in.Bottom}} {
		if band.to != nil {
			sent = append(sent, band.name)
			if band.to.Rank() < 0 {
				p.add(band.name, bad(FieldNotAllowed, "must be urgent, high, normal or low"))
			}
		}
	}
	switch {
	case len(sent) == 0:
		p.add(fieldBefore, bad(FieldRequired, "send one of before, after, top and bottom"))
	case len(sent) > 1:
		for _, name := range sent {
			p.add(name, bad(FieldNotAllowed, "send only one of before, after, top and bottom"))
		}
	}
	return p.refusal("move")
}

// CheckMoveNextTo is that the task a move names is not the one it moves: a task is not placed
// next to itself.
func CheckMoveNextTo(moving, other uuid.UUID, in MoveInput) error {
	if moving != other {
		return nil
	}
	name := fieldBefore
	if in.After != nil {
		name = fieldAfter
	}
	p := problems{bad(FieldNotAllowed, "names the task being moved: a task is placed next to another task").of(name)}
	return p.refusal("move")
}
