package domain

import (
	"cmp"
	"slices"
	"time"

	"github.com/google/uuid"
)

// The list of tasks (04#7): which tasks task.list matches, the order it reads them in (13.5) and
// where a page ends. The memory store runs these rules; the PostgreSQL store carries them as SQL,
// and the store contract suite holds the two to one answer over generated tasks (01#7.5, TS-3).

// Deleted says how a list treats soft-deleted tasks (DL-2).
type Deleted string

// The three ways; include and only need admin.
const (
	DeletedExclude Deleted = "exclude"
	DeletedInclude Deleted = "include"
	DeletedOnly    Deleted = "only"
)

// TaskFilter is task.list's filters (04#7.2), combined with AND; a list holds "any of" its values.
// Statuses empty means every open status, and the closed ones too when IncludeClosed.
type TaskFilter struct {
	Statuses      []Status     `json:"statuses,omitempty"`
	IncludeClosed bool         `json:"include_closed,omitempty"`
	Types         []TaskType   `json:"types,omitempty"`
	Priorities    []Priority   `json:"priorities,omitempty"`
	Lanes         []string     `json:"lanes,omitempty"`
	Projects      []string     `json:"projects,omitempty"`
	Repos         []string     `json:"repos,omitempty"`
	Areas         []string     `json:"areas,omitempty"`
	Risks         []Risk       `json:"risks,omitempty"`
	Resolutions   []Resolution `json:"resolutions,omitempty"`
	// Efforts and AgentKinds route a task to a worker (P-16, W2-34b).
	Efforts    []ReasoningEffort `json:"reasoning_efforts,omitempty"`
	AgentKinds []string          `json:"agent_kinds,omitempty"`
	// Tags must all be held; AnyTags at least one of them.
	Tags    []string `json:"tags,omitempty"`
	AnyTags []string `json:"any_tags,omitempty"`
	// Parent names the parent; TopLevel asks for tasks with none (parent=none).
	Parent      *uuid.UUID `json:"parent,omitempty"`
	TopLevel    bool       `json:"top_level,omitempty"`
	CreatedBy   *uuid.UUID `json:"created_by,omitempty"`
	ExternalRef *string    `json:"external_ref,omitempty"`
	// The times are exclusive: after is later than, before is earlier than; a null time matches none.
	CreatedAfter  *time.Time `json:"created_after,omitempty"`
	CreatedBefore *time.Time `json:"created_before,omitempty"`
	UpdatedAfter  *time.Time `json:"updated_after,omitempty"`
	ClosedAfter   *time.Time `json:"closed_after,omitempty"`
	DueBefore     *time.Time `json:"due_before,omitempty"`
	Deleted       Deleted    `json:"deleted,omitempty"`
	// Holders are the handles of the open attempt's holder; WaitingOnOwner keeps the tasks that wait
	// on the owner, or those that do not. Both read what stands beside the task (RelationsMatch).
	Holders        []string `json:"holders,omitempty"`
	WaitingOnOwner *bool    `json:"waiting_on_owner,omitempty"`
}

// Matches reports whether t passes every filter on the task itself; RelationsMatch has the rest.
func (f TaskFilter) Matches(t Task) bool {
	return f.statusMatches(t.Status) && f.deletedMatches(t.DeletedAt) && f.valuesMatch(t) && f.tagsMatch(t.Tags) &&
		f.parentMatches(t.ParentID) && f.timesMatch(t)
}

// RelationsMatch reports whether a task in status s passes the filters on what stands beside it: the
// handle of its open attempt's holder ("" for none) and whether a question on it is open.
func (f TaskFilter) RelationsMatch(s Status, holder string, openQuestion bool) bool {
	return anyOf(f.Holders, holder) && (f.WaitingOnOwner == nil || *f.WaitingOnOwner == WaitingOnOwner(s, openQuestion))
}

// WaitingOnOwner is 02#15's waiting_on_owner: the status says so, or a question is open.
func WaitingOnOwner(s Status, openQuestion bool) bool {
	return s == StatusNeedsOwner || s == StatusInReview || openQuestion
}

func (f TaskFilter) valuesMatch(t Task) bool {
	return anyOf(f.Types, t.Type) && anyOf(f.Priorities, t.Priority) &&
		anyOfP(f.Lanes, t.Lane) && anyOfP(f.Projects, t.Project) && anyOfP(f.Repos, t.Repo) && anyOfP(f.Areas, t.Area) &&
		anyOfP(f.Risks, t.Risk) && anyOfP(f.Resolutions, t.Resolution) &&
		anyOfP(f.Efforts, t.ReasoningEffort) && anyOfP(f.AgentKinds, t.AgentKind) &&
		(f.CreatedBy == nil || *f.CreatedBy == t.CreatedBy) && (f.ExternalRef == nil || anyOfP([]string{*f.ExternalRef}, t.ExternalRef))
}

func (f TaskFilter) timesMatch(t Task) bool {
	return after(f.CreatedAfter, &t.CreatedAt) && before(f.CreatedBefore, &t.CreatedAt) && after(f.UpdatedAfter, &t.UpdatedAt) &&
		after(f.ClosedAfter, t.ClosedAt) && before(f.DueBefore, t.DueAt)
}

func (f TaskFilter) statusMatches(s Status) bool {
	if len(f.Statuses) > 0 {
		return slices.Contains(f.Statuses, s)
	}
	return f.IncludeClosed || s.Open()
}

func (f TaskFilter) deletedMatches(at *time.Time) bool {
	switch f.Deleted {
	case DeletedInclude:
		return true
	case DeletedOnly:
		return at != nil
	case DeletedExclude:
	}
	return at == nil
}

func (f TaskFilter) tagsMatch(tags []string) bool {
	for _, want := range f.Tags {
		if !slices.Contains(tags, want) {
			return false
		}
	}
	return len(f.AnyTags) == 0 || slices.ContainsFunc(f.AnyTags, func(t string) bool { return slices.Contains(tags, t) })
}

func (f TaskFilter) parentMatches(p *uuid.UUID) bool {
	if f.TopLevel {
		return p == nil
	}
	return f.Parent == nil || (p != nil && *p == *f.Parent)
}

func anyOf[T comparable](values []T, v T) bool { return len(values) == 0 || slices.Contains(values, v) }

func anyOfP[T comparable](values []T, v *T) bool {
	return len(values) == 0 || (v != nil && slices.Contains(values, *v))
}

func after(bound, t *time.Time) bool  { return bound == nil || (t != nil && t.After(*bound)) }
func before(bound, t *time.Time) bool { return bound == nil || (t != nil && t.Before(*bound)) }

// SortKey is what a list is ordered by (04#7.3).
type SortKey string

// The sort keys; order is the one order of 13.5: priority, ordinal, number.
const (
	SortOrder           SortKey = "order"
	SortCreatedAt       SortKey = "created_at"
	SortUpdatedAt       SortKey = "updated_at"
	SortStatusChangedAt SortKey = "status_changed_at"
	SortDueAt           SortKey = "due_at"
	SortNumber          SortKey = "number"
)

// TaskSort is a sort key and its direction. Ties break by number, in the same direction, so every
// task has one place and a page can end anywhere.
type TaskSort struct {
	Key  SortKey `json:"key"`
	Desc bool    `json:"desc,omitempty"`
}

// ParseSort reads sort's value: a key, with - in front for descending; "" is the one order.
func ParseSort(s string) (TaskSort, bool) {
	out := TaskSort{Key: SortOrder}
	if s == "" {
		return out, true
	}
	if s[0] == '-' {
		out.Desc, s = true, s[1:]
	}
	out.Key = SortKey(s)
	switch out.Key {
	case SortOrder, SortCreatedAt, SortUpdatedAt, SortStatusChangedAt, SortDueAt, SortNumber:
		return out, true
	}
	return TaskSort{}, false
}

// Position is a task's place under a sort: the values its key compares, then its number. Rank
// and Ordinal serve the one order; At a sort by a time (nil for a task with none, last when
// ascending).
type Position struct {
	Rank    int        `json:"r,omitempty"`
	Ordinal string     `json:"o,omitempty"`
	At      *time.Time `json:"a,omitempty"`
	Number  int64      `json:"n"`
}

// PriorityRank is a priority's place in the one order: urgent first (13.5).
func PriorityRank(p Priority) int {
	return max(slices.Index([]Priority{PriorityUrgent, PriorityHigh, PriorityNormal, PriorityLow}, p), 0)
}

// PositionOf is t's place under s.
func (s TaskSort) PositionOf(t Task) Position {
	p := Position{Number: t.Number}
	switch s.Key {
	case SortOrder:
		p.Rank, p.Ordinal = PriorityRank(t.Priority), t.Ordinal
	case SortCreatedAt:
		p.At = &t.CreatedAt
	case SortUpdatedAt:
		p.At = &t.UpdatedAt
	case SortStatusChangedAt:
		p.At = &t.StatusChangedAt
	case SortDueAt:
		p.At = t.DueAt
	case SortNumber:
	}
	if p.At != nil {
		at := StorageTime(*p.At)
		p.At = &at
	}
	return p
}

// Compare is negative when a comes before b in s's order, positive after, zero at one place.
func (s TaskSort) Compare(a, b Position) int {
	c := cmp.Or(
		cmp.Compare(a.Rank, b.Rank), cmp.Compare(a.Ordinal, b.Ordinal), compareAt(a.At, b.At),
		cmp.Compare(a.Number, b.Number),
	)
	if s.Desc {
		return -c
	}
	return c
}

// compareAt orders times with null after every time.
func compareAt(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return a.Compare(*b)
}

// TaskQuery is one list's filters and sort: what a cursor belongs to.
type TaskQuery struct {
	Filter TaskFilter `json:"filter"`
	Sort   TaskSort   `json:"sort"`
}

// ListTasks is the list's rule over tasks held in memory: the tasks q matches, in q's order,
// after the position when one is given, at most limit.
func ListTasks(tasks []Task, q TaskQuery, from *Position, limit int) []Task {
	out := make([]Task, 0, min(len(tasks), limit))
	for _, t := range tasks {
		if q.Filter.Matches(t) && (from == nil || q.Sort.Compare(q.Sort.PositionOf(t), *from) > 0) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b Task) int { return q.Sort.Compare(q.Sort.PositionOf(a), q.Sort.PositionOf(b)) })
	return out[:min(len(out), limit)]
}

// SummaryViewFields are the task's fields in task.get's summary view (05#6 TaskSummary, P-20) as
// phase 2 holds it; the view adds the last notes and the link.
func SummaryViewFields() []string {
	return []string{
		"id", "key", fieldTitle, "type", "status", "status_reason", "status_note", "blocked_on", "priority", string(EntityLane),
		"parent_id", "due_at", "version", "last_event_seq",
	}
}

// SummaryFields are a task's fields in task.list's summary view (04#7.3), in table order; the
// derived values of that view come with the phases that build them.
func SummaryFields() []string {
	return []string{
		"id", "key", "number", "title", "type", "tags", "project", "repo", "status", "status_reason", "priority", "version",
		"lane", "parent_id", "last_event_seq", "created_at", "status_changed_at", "due_at", "deleted_at",
	}
}
