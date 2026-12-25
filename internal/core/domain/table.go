package domain

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"
)

// The writers of the field table, as 02#4 writes them.
const (
	wP   = WriterProducer
	wS   = WriterSystem
	wPC  = WriterProducer | WriterConsumer
	wPCO = WriterProducer | WriterConsumer | WriterObserver
)

// TaskFields returns the task's field table: every field of 02#4, in the doc's order.
func TaskFields() []Field {
	return slices.Concat(identityFields(), workflowFields(), estimateFields(), contractFields(),
		structureFields(), timeFields(), section("4.10",
			fld("custom", KindJSON, NullNever, wP, func(t *Task) slot { return customSlot{&t.Custom} }).max(CustomMax).def(json.RawMessage("{}")),
		))
}

func identityFields() []Field {
	return slices.Concat(
		section("4.1",
			fld("id", KindUUID, NullNever, wS, func(t *Task) slot { return val(&t.ID) }),
			fld("number", KindInt, NullNever, wS, func(t *Task) slot { return val(&t.Number) }).positive(),
			fld("key", KindText, NullNever, wS, func(t *Task) slot { return val(&t.Key) }).max(LineMax),
			fld("title", KindText, NullNever, wP, func(t *Task) slot { return val(&t.Title) }).max(TitleMax),
			fld("description", KindMarkdown, NullOK, wP, func(t *Task) slot { return opt(&t.Description) }),
			fld("type", KindEnum, NullNever, wP, func(t *Task) slot { return enumVal(&t.Type) }).of("task_type").def(string(TypeTask)),
			fld("external_ref", KindText, NullRule, wP, func(t *Task) slot { return opt(&t.ExternalRef) }),
		),
		section("4.2",
			fld("created_by", KindRef, NullNever, wS, func(t *Task) slot { return val(&t.CreatedBy) }).of("actor"),
			fld("source_kind", KindEnum, NullOK, wP, func(t *Task) slot { return enumOpt(&t.SourceKind) }).of("source_kind"),
			fld("source_ref", KindText, NullOK, wP, func(t *Task) slot { return opt(&t.SourceRef) }),
			fld("source_url", KindText, NullOK, wP, func(t *Task) slot { return opt(&t.SourceURL) }),
			fld("owner_words", KindMarkdown, NullRule, wP, func(t *Task) slot { return opt(&t.OwnerWords) }),
		),
		section("4.3",
			fld("tags", KindTextSet, NullNever, wP, func(t *Task) slot { return tagsSlot{&t.Tags} }).max(TagsMax).def([]string{}),
			fld("project", KindText, NullOK, wP, func(t *Task) slot { return opt(&t.Project) }),
			fld("repo", KindText, NullOK, wP, func(t *Task) slot { return opt(&t.Repo) }),
			fld("area", KindText, NullOK, wP, func(t *Task) slot { return opt(&t.Area) }),
		),
	)
}

func workflowFields() []Field {
	return slices.Concat(
		section("4.4",
			fld("status", KindEnum, NullNever, wS, func(t *Task) slot { return enumVal(&t.Status) }).of("status"),
			fld("status_reason", KindEnum, NullOK, wS, func(t *Task) slot { return enumOpt(&t.StatusReason) }).of("status_reason"),
			fld("status_note", KindText, NullOK, wPCO, func(t *Task) slot { return opt(&t.StatusNote) }),
			fld("blocked_on", KindText, NullRule, wPC, func(t *Task) slot { return opt(&t.BlockedOn) }),
			fld("resume_status", KindEnum, NullRule, wS, func(t *Task) slot { return enumOpt(&t.ResumeStatus) }).of("status"),
			fld("resolution", KindEnum, NullRule, wS, func(t *Task) slot { return enumOpt(&t.Resolution) }).of("resolution"),
			fld("priority", KindEnum, NullNever, wP, func(t *Task) slot { return enumVal(&t.Priority) }).of("priority").def(string(PriorityNormal)),
			fld("ordinal", KindText, NullNever, wS, func(t *Task) slot { return val(&t.Ordinal) }).max(LineMax),
			fld("version", KindInt, NullNever, wS, func(t *Task) slot { return val(&t.Version) }).positive().meta(),
		),
	)
}

func estimateFields() []Field {
	return slices.Concat(
		section("4.5",
			fld("effort", KindInt, NullOK, wP, func(t *Task) slot { return opt(&t.Effort) }).oneTo(5).scaled("1 minutes, 2 under an hour, 3 one session, 4 several sessions, 5 should be split"),
			fld("impact", KindInt, NullOK, wP, func(t *Task) slot { return opt(&t.Impact) }).oneTo(5).scaled("1 nice to have, 5 changes how the owner works"),
			fld("confidence", KindInt, NullOK, wP, func(t *Task) slot { return opt(&t.Confidence) }).oneTo(5).scaled("1 a guess, 5 sure"),
			fld("risk", KindEnum, NullOK, wP, func(t *Task) slot { return enumOpt(&t.Risk) }).of("risk"),
			fld("reversible", KindBool, NullOK, wP, func(t *Task) slot { return opt(&t.Reversible) }),
			fld("expected_minutes", KindInt, NullOK, wP, func(t *Task) slot { return opt(&t.ExpectedMinutes) }).oneTo(ExpectedMinutesMax).scaled("whole minutes for one attempt"),
		),
		section("4.6",
			fld("lane", KindRef, NullRule, wP, func(t *Task) slot { return opt(&t.Lane) }).of("lane").max(LineMax),
			fld("reasoning_effort", KindEnum, NullOK, wP, func(t *Task) slot { return enumOpt(&t.ReasoningEffort) }).of("reasoning_effort"),
			fld("agent_kind", KindText, NullOK, wP, func(t *Task) slot { return opt(&t.AgentKind) }),
			fld("requires_approval", KindBool, NullNever, wP, func(t *Task) slot { return val(&t.RequiresApproval) }).def(false),
			fld("approved_at", KindTime, NullOK, wS, func(t *Task) slot { return opt(&t.ApprovedAt) }),
			fld("approved_by", KindRef, NullOK, wS, func(t *Task) slot { return opt(&t.ApprovedBy) }).of("actor"),
			fld("review_required", KindBool, NullNever, wP, func(t *Task) slot { return val(&t.ReviewRequired) }).def(false),
		),
	)
}

func contractFields() []Field {
	md := func(name string, p func(*Task) **string) Field {
		return fld(name, KindMarkdown, NullOK, wP, func(t *Task) slot { return opt(p(t)) })
	}
	return section("4.7",
		md("goal", func(t *Task) **string { return &t.Goal }),
		md("scope", func(t *Task) **string { return &t.Scope }),
		md("allowed_changes", func(t *Task) **string { return &t.AllowedChanges }),
		md("verification", func(t *Task) **string { return &t.Verification }),
		md("prohibited", func(t *Task) **string { return &t.Prohibited }),
		md("data_handling", func(t *Task) **string { return &t.DataHandling }),
		md("known_context", func(t *Task) **string { return &t.KnownContext }),
		md("deliverable", func(t *Task) **string { return &t.Deliverable }),
		md("escalation", func(t *Task) **string { return &t.Escalation }),
	)
}

func structureFields() []Field {
	return slices.Concat(
		section("4.8",
			fld("parent_id", KindRef, NullOK, wP, func(t *Task) slot { return opt(&t.ParentID) }).of("task"),
			fld("current_attempt_id", KindRef, NullRule, wS, func(t *Task) slot { return opt(&t.CurrentAttemptID) }).of("attempt"),
			fld("attempt_count", KindInt, NullNever, wS, func(t *Task) slot { return val(&t.AttemptCount) }),
			fld("result_attempt_id", KindRef, NullRule, wS, func(t *Task) slot { return opt(&t.ResultAttemptID) }).of("attempt"),
			fld("last_event_seq", KindInt, NullNever, wS, func(t *Task) slot { return val(&t.LastEventSeq) }).meta(),
		),
	)
}

func timeFields() []Field {
	at := func(name string, p func(*Task) *time.Time) Field {
		return fld(name, KindTime, NullNever, wS, func(t *Task) slot { return val(p(t)) })
	}
	atOpt := func(name string, null Null, w Writer, p func(*Task) **time.Time) Field {
		return fld(name, KindTime, null, w, func(t *Task) slot { return opt(p(t)) })
	}
	return section("4.9",
		at("created_at", func(t *Task) *time.Time { return &t.CreatedAt }),
		at("updated_at", func(t *Task) *time.Time { return &t.UpdatedAt }).meta(),
		at("last_activity_at", func(t *Task) *time.Time { return &t.LastActivityAt }).meta(),
		at("status_changed_at", func(t *Task) *time.Time { return &t.StatusChangedAt }),
		atOpt("first_ready_at", NullOK, wS, func(t *Task) **time.Time { return &t.FirstReadyAt }),
		atOpt("ready_at", NullOK, wS, func(t *Task) **time.Time { return &t.ReadyAt }),
		atOpt("first_claimed_at", NullOK, wS, func(t *Task) **time.Time { return &t.FirstClaimedAt }),
		atOpt("first_started_at", NullOK, wS, func(t *Task) **time.Time { return &t.FirstStartedAt }),
		atOpt("closed_at", NullRule, wS, func(t *Task) **time.Time { return &t.ClosedAt }),
		atOpt("due_at", NullOK, wP, func(t *Task) **time.Time { return &t.DueAt }),
		atOpt("not_before", NullOK, wP, func(t *Task) **time.Time { return &t.NotBefore }),
		atOpt("deleted_at", NullOK, wS, func(t *Task) **time.Time { return &t.DeletedAt }),
	)
}

// section sets the section of 02#4 on each field.
func section(name string, fields ...Field) []Field {
	for i := range fields {
		fields[i].Section = name
	}
	return fields
}

func fld(name string, kind Kind, null Null, w Writer, s func(*Task) slot) Field {
	f := Field{Name: name, Kind: kind, Null: null, Writers: w, slot: s}
	switch kind {
	case KindText:
		f.Max = LineMax
	case KindMarkdown:
		f.Max = MarkdownMax
	case KindUUID, KindInt, KindBool, KindTime, KindEnum, KindRef, KindTextSet, KindJSON:
	}
	return f
}

func (f Field) of(name string) Field { f.Of = name; return f }
func (f Field) max(n int64) Field    { f.Max = n; return f }
func (f Field) oneTo(hi int64) Field { f.Min, f.Max = 1, hi; return f }

// scaled names what the numbers of a field's range mean (02#4.5).
func (f Field) scaled(s string) Field { f.Scale = s; return f }
func (f Field) positive() Field       { f.Min = 1; return f }
func (f Field) def(v any) Field       { f.Default = v; return f }
func (f Field) meta() Field           { f.Meta = true; return f }

// slot reads and writes one field of one task. set reports false, and writes nothing, when v is
// not of the field's Go type.
type slot interface {
	get() any
	set(v any) bool
}

type valSlot[T comparable] struct{ p *T }

func val[T comparable](p *T) slot { return valSlot[T]{p} }
func (s valSlot[T]) get() any     { return *s.p }
func (s valSlot[T]) set(v any) bool {
	x, ok := v.(T)
	if ok {
		*s.p = x
	}
	return ok
}

type optSlot[T any] struct{ p **T }

func opt[T any](p **T) slot { return optSlot[T]{p} }
func (s optSlot[T]) get() any {
	if *s.p == nil {
		return nil
	}
	return **s.p
}

func (s optSlot[T]) set(v any) bool {
	if v == nil {
		*s.p = nil
		return true
	}
	x, ok := v.(T)
	if ok {
		*s.p = &x
	}
	return ok
}

type enumSlot[T ~string] struct{ p *T }

func enumVal[T ~string](p *T) slot { return enumSlot[T]{p} }
func (s enumSlot[T]) get() any     { return string(*s.p) }
func (s enumSlot[T]) set(v any) bool {
	x, ok := v.(string)
	if ok {
		*s.p = T(x)
	}
	return ok
}

type enumOptSlot[T ~string] struct{ p **T }

func enumOpt[T ~string](p **T) slot { return enumOptSlot[T]{p} }
func (s enumOptSlot[T]) get() any {
	if *s.p == nil {
		return nil
	}
	return string(**s.p)
}

func (s enumOptSlot[T]) set(v any) bool {
	if v == nil {
		*s.p = nil
		return true
	}
	x, ok := v.(string)
	if ok {
		e := T(x)
		*s.p = &e
	}
	return ok
}

type tagsSlot struct{ p *[]string }

func (s tagsSlot) get() any { return append([]string{}, *s.p...) }
func (s tagsSlot) set(v any) bool {
	x, ok := v.([]string)
	if ok {
		*s.p = append([]string{}, x...)
	}
	return ok
}

type customSlot struct{ p *json.RawMessage }

func (s customSlot) get() any { return json.RawMessage(bytes.Clone(*s.p)) }
func (s customSlot) set(v any) bool {
	x, ok := v.(json.RawMessage)
	if ok {
		*s.p = bytes.Clone(x)
	}
	return ok
}
