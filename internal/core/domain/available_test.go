package domain_test

import (
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TestOfferedFollowsTheTransitionTable: a move is offered exactly from the statuses the table has
// it from; task.update and an operation with no row are offered in every status.
func TestOfferedFollowsTheTransitionTable(t *testing.T) {
	open, _ := domain.StatusesOf(domain.GroupOpen)
	closed, _ := domain.StatusesOf(domain.GroupClosed)
	for _, s := range append(open, closed...) {
		task := domain.Task{Status: s, RequiresApproval: true, StatusReason: new(domain.ReasonApproval)}
		for _, r := range domain.Transitions() {
			want := r.Op == domain.OpTaskUpdate || slices.Contains(domain.AllowedFrom(s), r.Op)
			if got := domain.Offered(&task, r.Op); got != want {
				t.Errorf("%s from %s: offered %v, want %v", r.Op, s, got, want)
			}
		}
		if !domain.Offered(&task, "comment.add") {
			t.Errorf("comment.add is not offered from %s", s)
		}
	}
}

// TestAnApprovalIsOfferedOnlyWhileOneIsPending: a task that waits on a question has none to decide.
func TestAnApprovalIsOfferedOnlyWhileOneIsPending(t *testing.T) {
	if domain.Offered(&domain.Task{Status: domain.StatusNeedsOwner}, domain.OpTaskDecideApproval) {
		t.Error("an approval is offered on a task that waits on a question")
	}
}
