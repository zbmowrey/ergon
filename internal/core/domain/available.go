package domain

import "slices"

// Offered reports whether task t's state lets op be asked for now (available_operations, 02#15;
// decision ERG-2348): a move only from a status the transition table has it from, an approval only
// while one is pending, a delete only on a closed task not yet deleted, a restore only on a deleted
// one. An operation with no such rule is offered in every state. What the state does not tell (the
// ready rule, the holder, open children, a comment's author) is left to the call's own refusal.
func Offered(t *Task, op string) bool {
	switch op {
	case OpTaskUpdate: // its row (T-25) is a side effect of a change, not where it may be called
		return true
	case OpTaskDecideApproval:
		return t.Status == StatusNeedsOwner && ApprovalPending(t)
	case OpTaskDelete:
		return t.DeletedAt == nil && !t.Status.Open()
	case OpTaskRestore:
		return t.DeletedAt != nil
	}
	moves := slices.ContainsFunc(Transitions(), func(r Transition) bool { return r.Op == op })
	return !moves || len(rowsFor(op, t.Status)) > 0
}
