package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Task is one task with every field of docs/02-domain-model.md section 4. A nullable field is a
// pointer and nil is null: never an empty string, a zero or a made-up default (02#1). Fields are
// read and written generically through the field table (TaskFields, decision P2-j).
type Task struct {
	// 4.1 Identity
	ID          uuid.UUID
	Number      int64
	Key         string
	Title       string
	Description *string
	Type        TaskType
	ExternalRef *string
	// 4.2 Origin
	CreatedBy  uuid.UUID
	SourceKind *SourceKind
	SourceRef  *string
	SourceURL  *string
	OwnerWords *string
	// 4.3 Classification. Tags is a set held sorted; empty is an empty slice, never nil.
	Tags    []string
	Project *string
	Repo    *string
	Area    *string
	// 4.4 Workflow
	Status       Status
	StatusReason *StatusReason
	StatusNote   *string
	BlockedOn    *string
	ResumeStatus *Status
	Resolution   *Resolution
	Priority     Priority
	Ordinal      string
	Version      int64
	// 4.5 Estimates
	Effort          *int64
	Impact          *int64
	Confidence      *int64
	Risk            *Risk
	Reversible      *bool
	ExpectedMinutes *int64
	// 4.6 Routing. Lane is the lane's key (02#6: a lane's key is its unique, unchanging name).
	Lane             *string
	ReasoningEffort  *ReasoningEffort
	AgentKind        *string
	RequiresApproval bool
	ApprovedAt       *time.Time
	ApprovedBy       *uuid.UUID
	ReviewRequired   bool
	// 4.7 Work contract
	Goal           *string
	Scope          *string
	AllowedChanges *string
	Verification   *string
	Prohibited     *string
	DataHandling   *string
	KnownContext   *string
	Deliverable    *string
	Escalation     *string
	// 4.8 Structure and claim
	ParentID         *uuid.UUID
	CurrentAttemptID *uuid.UUID
	AttemptCount     int64
	ResultAttemptID  *uuid.UUID
	LastEventSeq     int64
	// 4.9 Times, in UTC to the microsecond (StorageTime)
	CreatedAt       time.Time
	UpdatedAt       time.Time
	LastActivityAt  time.Time
	StatusChangedAt time.Time
	FirstReadyAt    *time.Time
	ReadyAt         *time.Time
	FirstClaimedAt  *time.Time
	FirstStartedAt  *time.Time
	ClosedAt        *time.Time
	DueAt           *time.Time
	NotBefore       *time.Time
	DeletedAt       *time.Time
	// 4.10 Custom: a JSON object, {} when empty
	Custom json.RawMessage
}

// StorageTime is t in UTC, cut to the microsecond: every time the store keeps (02#4.9).
func StorageTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}
