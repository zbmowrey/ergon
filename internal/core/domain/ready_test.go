package domain_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// readyTask is a task in status s that meets the ready rule.
func readyTask(s domain.Status) domain.Task {
	return domain.Task{Title: "t", Goal: new("g"), Lane: new("opus"), Status: s}
}

func with(t domain.Task, change func(*domain.Task)) domain.Task {
	change(&t)
	return t
}

func TestReadyRuleListsWhatIsMissing(t *testing.T) {
	cases := []struct {
		task  domain.Task
		facts domain.ReadyFacts
		want  string
	}{
		{readyTask("inbox"), domain.ReadyFacts{}, ""},
		{domain.Task{}, domain.ReadyFacts{}, "title goal lane"},
		{readyTask("inbox"), domain.ReadyFacts{LaneArchived: true, OpenBlockingQuestions: 1}, "lane_archived open_blocking_question"},
		{domain.Task{Title: "t", Goal: new("g")}, domain.ReadyFacts{HasChildren: true}, ""},
		{domain.Task{Title: "t", Goal: new("g"), Type: "group"}, domain.ReadyFacts{}, ""},
	}
	for i, c := range cases {
		if got := joined(domain.ReadyMissing(&c.task, c.facts)); got != c.want {
			t.Errorf("case %d: ReadyMissing = %q, want %q", i, got, c.want)
		}
	}
}

func TestApprovalLapsesWhenTheApprovedContractChanges(t *testing.T) {
	approved := with(readyTask("ready"), func(t *domain.Task) { t.ApprovedAt = new(fixedNow()) })
	for _, field := range domain.ApprovedFields() {
		if !domain.ApprovalLapses(&approved, []string{field}) {
			t.Errorf("approval survived a change to %s", field)
		}
	}
	claimedOnce := with(approved, func(t *domain.Task) { t.AttemptCount = 1 })
	cases := []struct {
		task    domain.Task
		changed []string
		want    bool
	}{
		{approved, []string{"title", "scope"}, true},
		{approved, []string{"lane"}, true},
		{approved, []string{"priority", "tags"}, false},
		{claimedOnce, []string{"goal"}, true},
		{claimedOnce, []string{"requires_approval"}, true},
		{readyTask("ready"), []string{"goal"}, false},
	}
	for i, c := range cases {
		if got := domain.ApprovalLapses(&c.task, c.changed); got != c.want {
			t.Errorf("case %d: ApprovalLapses = %v, want %v", i, got, c.want)
		}
	}
}

func TestApprovalPendingIsItemFourOfTheRule(t *testing.T) {
	needs := readyTask("inbox")
	needs.RequiresApproval = true
	approved := needs
	approved.ApprovedAt = new(fixedNow())
	for _, c := range []struct {
		task domain.Task
		want bool
	}{{readyTask("inbox"), false}, {needs, true}, {approved, false}} {
		if got := domain.ApprovalPending(&c.task); got != c.want {
			t.Errorf("ApprovalPending(requires %v, approved %v) = %v", c.task.RequiresApproval, c.task.ApprovedAt != nil, got)
		}
	}
}
