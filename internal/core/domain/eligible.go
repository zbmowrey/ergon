package domain

import (
	"slices"
	"time"
)

// The codes of not_eligible_because (02#15), then the two parts of CL-1 that depend on who asks:
// the claim's lane (LN-1, LN-2) and the holder's agent kind.
const (
	NotEligibleStatus            = "status"
	NotEligibleParent            = "parent"
	NotEligibleDependencyOpen    = "dependency_open"
	NotEligibleDependencyDropped = "dependency_dropped"
	NotEligibleNotBefore         = "not_before"
	NotEligibleLaneArchived      = "lane_archived"
	NotEligibleApproval          = "approval" // only with passkeys on (02#11.1)
	NotEligibleLane              = "lane"
	NotEligibleAgentKind         = "agent_kind"
)

// EligibilityFacts is what rule CL-1 needs beyond the task's row: whether it has a child, the
// statuses of the tasks it depends_on, and whether its lane is archived.
type EligibilityFacts struct {
	HasChildren  bool
	Dependencies []Status
	LaneArchived bool
	Approval     bool // a task that needs an approval has to have it (02#11.1, PK-5)
}

// NotEligibleBecause is the derived value of 02#15: why t cannot be claimed at now, by the parts
// of CL-1 that do not depend on who asks, in the doc's order; empty when it can.
func NotEligibleBecause(t *Task, f EligibilityFacts, now time.Time) []string {
	var out []string
	if t.Status != StatusReady {
		out = append(out, NotEligibleStatus)
	}
	if t.Type == TypeGroup || f.HasChildren {
		out = append(out, NotEligibleParent)
	}
	out = append(out, DependencyBlockers(f.Dependencies)...)
	if t.NotBefore != nil && now.Before(*t.NotBefore) {
		out = append(out, NotEligibleNotBefore)
	}
	if f.LaneArchived {
		out = append(out, NotEligibleLaneArchived)
	}
	if f.Approval && ApprovalPending(t) {
		out = append(out, NotEligibleApproval)
	}
	return out
}

// LaneFits is LN-1 and LN-2: a claim for lane l takes a task of l or of any; with includeAccepted,
// also a task of a lane in l's accepts_from. accepted says the second rule was needed.
func LaneFits(taskLane *string, l Lane, includeAccepted bool) (fits, accepted bool) {
	switch {
	case taskLane == nil:
		return false, false
	case *taskLane == l.Key || *taskLane == LaneAny:
		return true, false
	case includeAccepted && slices.Contains(l.AcceptsFrom, *taskLane):
		return true, true
	}
	return false, false
}

// AgentKindFits is CL-1's agent kind: a task that names one goes only to a holder of that kind.
func AgentKindFits(t *Task, holderKind *string) bool {
	return t.AgentKind == nil || (holderKind != nil && *holderKind == *t.AgentKind)
}

// NotEligibleError is CL-3's refusal of a claim by id on a task that cannot be claimed, with what
// is in the way.
func NotEligibleError(because []string) error {
	return &RefusalError{
		Code: CodeNotEligible, Detail: "the task cannot be claimed now", NotEligibleBecause: because,
	}
}

// DependencyBlockers gives the reasons a claim or first start must wait.
func DependencyBlockers(statuses []Status) []string {
	var out []string
	if slices.ContainsFunc(statuses, func(s Status) bool { return s != StatusDone && s != StatusDropped }) {
		out = append(out, NotEligibleDependencyOpen)
	}
	if slices.Contains(statuses, StatusDropped) {
		out = append(out, NotEligibleDependencyDropped)
	}
	return out
}
