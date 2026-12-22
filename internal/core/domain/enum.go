package domain

import (
	"slices"
	"strings"
)

// The enums of docs/02-domain-model.md section 5. Values are lower case with underscores, the
// same in the API, in MCP and in storage. An enum grows by adding values; a value is never
// renamed or reused. Enums() is the one list of them, for validation and meta.describe; the
// enums the task's rules use also have a type and constants.

// Status is where a task stands in the state machine (02#13).
type Status string

// The statuses. The empty status is a task that does not exist yet: the "(new)" of T-01.
const (
	StatusNew        Status = ""
	StatusInbox      Status = "inbox"
	StatusReady      Status = "ready"
	StatusClaimed    Status = "claimed"
	StatusInProgress Status = "in_progress"
	StatusNeedsOwner Status = "needs_owner"
	StatusBlocked    Status = "blocked"
	StatusInReview   Status = "in_review"
	StatusDone       Status = "done"
	StatusDropped    Status = "dropped"
)

// Open reports whether s is a status outside the closed group (02#5).
func (s Status) Open() bool {
	switch s {
	case StatusInbox, StatusReady, StatusClaimed, StatusInProgress, StatusNeedsOwner, StatusBlocked,
		StatusInReview:
		return true
	case StatusNew, StatusDone, StatusDropped:
		return false
	}
	return false
}

// StatusReason says why a task is in its status: a code set by the operation that put it there.
type StatusReason string

// The status reasons.
const (
	ReasonUnreadied         StatusReason = "unreadied"
	ReasonApprovalDeclined  StatusReason = "approval_declined"
	ReasonReopened          StatusReason = "reopened"
	ReasonReleased          StatusReason = "released"
	ReasonLeaseExpired      StatusReason = "lease_expired"
	ReasonChangesRequested  StatusReason = "changes_requested"
	ReasonUnblocked         StatusReason = "unblocked"
	ReasonAnswered          StatusReason = "answered"
	ReasonApproved          StatusReason = "approved"
	ReasonRevived           StatusReason = "revived"
	ReasonQuestion          StatusReason = "question"
	ReasonApproval          StatusReason = "approval"
	ReasonManual            StatusReason = "manual"
	ReasonNoResponse        StatusReason = "no_response"
	ReasonAttemptBlocked    StatusReason = "attempt_blocked"
	ReasonAttemptPartial    StatusReason = "attempt_partial"
	ReasonAttemptFailed     StatusReason = "attempt_failed"
	ReasonAttemptsExhausted StatusReason = "attempts_exhausted"
)

// Resolution says how a closed task ended: completed with done, the others with dropped.
type Resolution string

// The resolutions.
const (
	ResolutionCompleted  Resolution = "completed"
	ResolutionWontDo     Resolution = "wont_do"
	ResolutionDuplicate  Resolution = "duplicate"
	ResolutionSuperseded Resolution = "superseded"
	ResolutionObsolete   Resolution = "obsolete"
)

// TaskType is what kind of work a task is.
type TaskType string

// The task types.
const (
	TypeTask     TaskType = "task"
	TypeBug      TaskType = "bug"
	TypeResearch TaskType = "research"
	TypeChore    TaskType = "chore"
	TypeDecision TaskType = "decision"
	TypeGroup    TaskType = "group"
)

// Priority is a task's band in the one ordered list (02#13.5), urgent first.
type Priority string

// The priorities, in order.
const (
	PriorityUrgent Priority = "urgent"
	PriorityHigh   Priority = "high"
	PriorityNormal Priority = "normal"
	PriorityLow    Priority = "low"
)

// Rank is the priority's place in the order of 13.5: 0 for urgent to 3 for low, -1 for anything
// that is not a priority.
func (p Priority) Rank() int {
	return slices.Index([]Priority{PriorityUrgent, PriorityHigh, PriorityNormal, PriorityLow}, p)
}

// Risk is how bad a mistake in the work would be.
type Risk string

// The risks.
const (
	RiskLow    Risk = "low"
	RiskMedium Risk = "medium"
	RiskHigh   Risk = "high"
)

// ReasoningEffort is passed to the agent as it is.
type ReasoningEffort string

// The reasoning efforts.
const (
	EffortLow    ReasoningEffort = "low"
	EffortMedium ReasoningEffort = "medium"
	EffortHigh   ReasoningEffort = "high"
	EffortXHigh  ReasoningEffort = "xhigh"
	EffortMax    ReasoningEffort = "max"
)

// SourceKind is where a task came from.
type SourceKind string

// The source kinds.
const (
	SourceConversation SourceKind = "conversation"
	SourceAgentSession SourceKind = "agent_session"
	SourceSchedule     SourceKind = "schedule"
	SourceDashboard    SourceKind = "dashboard"
	SourceImport       SourceKind = "import"
	SourceAPI          SourceKind = "api"
)

// Capability is what an actor may do (02#3).
type Capability string

// The capabilities.
const (
	CapRead     Capability = "read"
	CapProduce  Capability = "produce"
	CapConsume  Capability = "consume"
	CapDispatch Capability = "dispatch"
	CapRelay    Capability = "relay"
	CapAdmin    Capability = "admin"
	// CapReport lets a scheduler report its runs (02#22), and nothing else.
	CapReport Capability = "report"
)

// Entity is what kind of row an audit event is about (02#5, 02#12).
type Entity string

// The entities.
const (
	EntityTask       Entity = "task"
	EntityComment    Entity = "comment"
	EntityAttachment Entity = "attachment"
	EntityLink       Entity = "link"
	EntityAttempt    Entity = "attempt"
	EntityQuestion   Entity = "question"
	EntityActor      Entity = "actor"
	EntityLane       Entity = "lane"
	EntityTag        Entity = "tag"
	EntitySetting    Entity = "setting"
	EntityView       Entity = "view"
	EntityCredential Entity = "credential"
	EntityRun        Entity = "run"
)

// ReasonsFor returns the status reasons a task in status s may carry (02#5), and whether it may
// carry none. Inbox also takes unblocked, approved and answered: T-21 and T-13 fall back to inbox
// with the reason of their operation when the ready rule fails (13.3 binds; decision W2-10a).
func ReasonsFor(s Status) (reasons []StatusReason, nullOK bool) {
	switch s {
	case StatusInbox:
		return []StatusReason{
			ReasonUnreadied, ReasonApprovalDeclined, ReasonReopened, ReasonUnblocked,
			ReasonApproved, ReasonAnswered,
		}, true
	case StatusReady:
		return []StatusReason{
			ReasonReleased, ReasonLeaseExpired, ReasonChangesRequested, ReasonUnblocked,
			ReasonAnswered, ReasonApproved, ReasonReopened,
		}, true
	case StatusInProgress:
		return []StatusReason{ReasonAnswered, ReasonRevived}, true
	case StatusClaimed:
		return []StatusReason{ReasonRevived}, true
	case StatusNeedsOwner:
		return []StatusReason{ReasonQuestion, ReasonApproval}, false
	case StatusBlocked:
		return []StatusReason{
			ReasonManual, ReasonNoResponse, ReasonAttemptBlocked, ReasonAttemptPartial,
			ReasonAttemptFailed, ReasonAttemptsExhausted,
		}, false
	case StatusInReview, StatusDone, StatusDropped:
		return nil, true
	case StatusNew:
		return nil, false
	}
	return nil, false
}

// Enum is one enum of 02#5: its name and its values, in the doc's order.
type Enum struct {
	Name   string
	Values []string
}

// Has reports whether v is one of the enum's values.
func (e Enum) Has(v string) bool { return slices.Contains(e.Values, v) }

func enum[T ~string](name string, values ...T) Enum {
	e := Enum{Name: name, Values: make([]string, len(values))}
	for i, v := range values {
		e.Values[i] = string(v)
	}
	return e
}

// words is an enum whose values no rule of this package names yet; the package that comes to use
// one gives it a type and constants, and the values stay listed here.
func words(name, values string) Enum { return Enum{Name: name, Values: strings.Fields(values)} }

// Enums returns every enum of 02#5 with its values, in the doc's order: the one list that
// validation and meta.describe read.
func Enums() []Enum {
	return []Enum{
		enum("status", StatusInbox, StatusReady, StatusClaimed, StatusInProgress, StatusNeedsOwner,
			StatusBlocked, StatusInReview, StatusDone, StatusDropped),
		enum("status_reason", ReasonUnreadied, ReasonApprovalDeclined, ReasonReopened, ReasonReleased,
			ReasonLeaseExpired, ReasonChangesRequested, ReasonUnblocked, ReasonAnswered, ReasonApproved,
			ReasonRevived, ReasonQuestion, ReasonApproval, ReasonManual, ReasonNoResponse,
			ReasonAttemptBlocked, ReasonAttemptPartial, ReasonAttemptFailed, ReasonAttemptsExhausted),
		enum("resolution", ResolutionCompleted, ResolutionWontDo, ResolutionDuplicate,
			ResolutionSuperseded, ResolutionObsolete),
		enum("task_type", TypeTask, TypeBug, TypeResearch, TypeChore, TypeDecision, TypeGroup),
		enum("priority", PriorityUrgent, PriorityHigh, PriorityNormal, PriorityLow),
		enum("risk", RiskLow, RiskMedium, RiskHigh),
		enum("reasoning_effort", EffortLow, EffortMedium, EffortHigh, EffortXHigh, EffortMax),
		enum("source_kind", SourceConversation, SourceAgentSession, SourceSchedule, SourceDashboard,
			SourceImport, SourceAPI),
		words("actor_kind", "human agent system"),
		enum("capability", CapRead, CapProduce, CapConsume, CapDispatch, CapRelay, CapAdmin, CapReport),
		words("link_kind", "depends_on duplicate_of supersedes follow_up_of related_to"),
		words("comment_kind", "note decision tried failed worked learned next"),
		words("attachment_kind", "file link path commit pull_request knowledge"),
		words("attachment_role", "context evidence other"),
		words("attempt_state", "claimed running waiting ended"),
		words("attempt_outcome", "done partial blocked failed released expired cancelled"),
		words("question_state", "open answered withdrawn"),
		enum("surface", SurfaceAPI, SurfaceMCP, SurfaceUI, SurfaceSystem),
		enum("entity", EntityTask, EntityComment, EntityAttachment, EntityLink, EntityAttempt, EntityQuestion,
			EntityActor, EntityLane, EntityTag, EntitySetting, EntityView, EntityCredential, EntityRun),
		enum("run_state", RunStates()...),
	}
}

// EnumNamed returns the enum of 02#5 with the given name.
func EnumNamed(name string) (Enum, bool) {
	all := Enums()
	i := slices.IndexFunc(all, func(e Enum) bool { return e.Name == name })
	if i < 0 {
		return Enum{}, false
	}
	return all[i], true
}
