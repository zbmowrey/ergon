package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TestOfferedFollowsTheTransitionTable: a move is offered exactly from the statuses the table has
// it from; task.update and an operation with no row are offered in every status.
func TestOfferedFollowsTheTransitionTable(t *testing.T) {
	open, _ := domain.StatusesOf(domain.GroupOpen)
	closed, _ := domain.StatusesOf(domain.GroupClosed)
	for _, s := range append(open, closed...) {
		task := domain.Task{Status: s, RequiresApproval: true}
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

// TestOfferedReadsMoreThanTheStatus: an approval is offered only while one is pending, a delete only
// on a closed task not yet deleted, a restore only on a deleted one.
func TestOfferedReadsMoreThanTheStatus(t *testing.T) {
	now := time.Unix(0, 0)
	for _, c := range []struct {
		task domain.Task
		op   string
		want bool
	}{
		{domain.Task{Status: domain.StatusNeedsOwner, RequiresApproval: true}, domain.OpTaskDecideApproval, true},
		{domain.Task{Status: domain.StatusNeedsOwner}, domain.OpTaskDecideApproval, false},
		{domain.Task{Status: domain.StatusReady}, domain.OpTaskDelete, false},
		{domain.Task{Status: domain.StatusDone}, domain.OpTaskDelete, true},
		{domain.Task{Status: domain.StatusDone, DeletedAt: &now}, domain.OpTaskDelete, false},
		{domain.Task{Status: domain.StatusDone}, domain.OpTaskRestore, false},
		{domain.Task{Status: domain.StatusDone, DeletedAt: &now}, domain.OpTaskRestore, true},
	} {
		if got := domain.Offered(&c.task, c.op); got != c.want {
			t.Errorf("%s on %+v: offered %v, want %v", c.op, c.task, got, c.want)
		}
	}
}
