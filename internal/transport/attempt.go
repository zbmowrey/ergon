package transport

import (
	"maps"
	"strconv"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Members an attempt answer or a claim names that other answers name too.
const (
	fieldLane        = "lane"
	fieldAgentKind   = "agent_kind"
	fieldExpiresAt   = "expires_at"
	fieldVersion     = "version"
	fieldAttempt     = "attempt"
	fieldClaimed     = "claimed"
	fieldFormat      = "format"
	fieldSessionRef  = "session_ref"
	fieldWorkerLabel = "worker_label"
	fieldModel       = "model"
	fieldTask        = "task"
	fieldNumber      = "number"
	fieldOutcome     = "outcome"
)

// AttemptJSON is an attempt as 05#6's AttemptView: its claim and lease fields, the actors by handle,
// the lease state the clock reads and, once attempt.finish wrote them, the result fields (05#6
// FinishedAttempt) and the usage once attempt.record_usage wrote it (C-19).
func AttemptJSON(v ops.AttemptView) map[string]any {
	a := v.Attempt
	out := map[string]any{}
	if a.Summary != nil { // every finish has a summary (R-1): only a finished attempt carries its result
		out = resultJSON(a.Result)
	}
	if !a.Empty() { // usage is there once something was recorded (C-19)
		maps.Copy(out, usageJSON(a.Usage))
	}
	maps.Copy(out, map[string]any{
		"id": a.ID.String(), fieldTaskID: a.TaskID.String(), fieldNumber: a.Number, "state": string(a.State), fieldOutcome: orNil(a.Outcome),
		"holder": v.Holder, "claimed_by": v.ClaimedBy, fieldLane: a.Lane, "task_lane": a.TaskLane, fieldWorkerLabel: orNil(a.WorkerLabel),
		fieldSessionRef: orNil(a.SessionRef), fieldAgentKind: orNil(a.AgentKind), fieldModel: orNil(a.Model), "claimed_at": wire(a.ClaimedAt),
		"started_at": wire(a.StartedAt), "lease_expires_at": wire(a.LeaseExpiresAt), "lease_state": string(v.LeaseState),
		"heartbeat_seconds": v.HeartbeatSeconds, "last_heartbeat_at": wire(a.LastHeartbeatAt), "heartbeat_count": a.HeartbeatCount,
		"progress_note": orNil(a.ProgressNote), "progress_at": wire(a.ProgressAt), "nudge_count": a.NudgeCount, "last_nudge_at": wire(a.LastNudgeAt),
		"ended_at": wire(a.EndedAt), "ended_by": orNil(v.EndedBy), "end_note": orNil(a.EndNote),
	})
	return out
}

// LeaseJSON is the lease a holder keeps (CL-4), or null once the attempt has none.
func LeaseJSON(l *ops.LeaseTerms) any {
	if l == nil {
		return nil
	}
	return map[string]any{fieldExpiresAt: wire(l.ExpiresAt), "heartbeat_seconds": l.HeartbeatSeconds, "late_after_seconds": l.LateAfterSeconds}
}

// TaskRefJSON is a task's identity and where it stands (05#6 TaskRef, 04#6.1's attempt answer).
func TaskRefJSON(t domain.Task) map[string]any {
	return map[string]any{
		"id": t.ID.String(), fieldKey: t.Key, fieldStatus: string(t.Status), "status_reason": orNil(t.StatusReason),
		fieldVersion: t.Version, "last_event_seq": t.LastEventSeq,
	}
}

// ClaimJSON is queue.claim's answer (04#6.1): nothing claimed, with what waits; or the attempt, the
// task, the lease and the bundle, or with format brief the Markdown brief in its place (FX-22).
func ClaimJSON(ans ops.ClaimAnswer, format string, surface domain.Surface) map[string]any {
	if !ans.Claimed {
		waiting := map[string]any{}
		for why, n := range ans.Waiting {
			waiting[why] = n
		}
		return map[string]any{fieldClaimed: false, "eligible_count": 0, "waiting": waiting}
	}
	out := map[string]any{
		fieldClaimed: true, "accepted": ans.Accepted, fieldAttempt: AttemptJSON(*ans.Attempt), fieldTask: TaskRefJSON(*ans.Task),
		"lease": LeaseJSON(ans.Lease), "notices": []any{},
	}
	switch {
	case ans.Bundle == nil:
	case format == FormatBrief:
		out["brief"], _ = BriefBody(*ans.Bundle, surface)
	default:
		out["bundle"] = BundleBody(*ans.Bundle, surface)
	}
	return out
}

// AttemptAnswerJSON is an attempt operation's answer (04#6.1): the attempt, its task, the lease,
// the notices of what others did to the task (CL-6) and whether the call revived the attempt (CL-10).
func AttemptAnswerJSON(ans ops.AttemptAnswer) map[string]any {
	return map[string]any{
		fieldAttempt: AttemptJSON(ans.Attempt), fieldTask: TaskRefJSON(*ans.Task), "lease": LeaseJSON(ans.Lease),
		"notices": NoticesJSON(ans.Notices), "revived": ans.Revived,
	}
}

// AttemptGotJSON is attempt.get's answer (05#7.4): the attempt's fields and its task.
func AttemptGotJSON(g ops.AttemptGot) map[string]any {
	out := AttemptJSON(g.Attempt)
	out[fieldTask] = TaskRefJSON(g.Task)
	return out
}

// ParseAttemptList reads attempt.list's query (04#7, FX-25): each filter is any of its values,
// repeated or separated by commas; order, limit and cursor.
func ParseAttemptList(values func(string) []string) (ops.AttemptList, *ParamError) {
	many := func(name string) []string {
		var out []string
		for _, v := range values(name) {
			out = append(out, strings.Split(v, ",")...)
		}
		return out
	}
	one := func(name string) string {
		if v := values(name); len(v) > 0 {
			return v[0]
		}
		return ""
	}
	in := ops.AttemptList{
		Tasks: many(fieldTask), Holders: many("holder"), ClaimedBy: many("claimed_by"), Lanes: many(fieldLane),
		States: many("state"), Outcomes: many(fieldOutcome), LeaseStates: many("lease_state"), Order: one("order"), Cursor: one("cursor"),
	}
	if s := one(argLimit); s != "" {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return in, &ParamError{Name: argLimit, Code: domain.FieldWrongType, Problem: mustBeWhole}
		}
		in.Limit = int(n)
	}
	return in, nil
}

// fieldSummary is a result's summary (R-1) and a notice's line (CL-6).
const (
	fieldSummary  = "summary"
	fieldVerified = "verified"
	fieldFindings = "findings"
)

// NoticesJSON is the notices list of 04#5: {seq, occurred_at, action, actor, summary, fields}, oldest
// first; an empty list means nothing changed.
func NoticesJSON(notices []ops.Notice) []any {
	out := make([]any, 0, len(notices))
	for _, n := range notices {
		out = append(out, map[string]any{
			"seq": n.Seq, "occurred_at": n.OccurredAt, "action": n.Action, fieldActor: n.Actor, fieldSummary: n.Summary, "fields": append([]string{}, n.Fields...),
		})
	}
	return out
}

// PeekJSON is queue.peek's answer (W4-01d): one entry a lane, with its next tasks as short rows.
func PeekJSON(lanes []ops.LanePeek) map[string]any {
	out := make([]map[string]any, 0, len(lanes))
	for _, p := range lanes {
		next := make([]map[string]any, 0, len(p.Next))
		for _, t := range p.Next {
			next = append(next, map[string]any{
				"id": t.ID.String(), fieldKey: t.Key, fieldTitle: t.Title, "priority": string(t.Priority), fieldLane: orNil(t.Lane),
			})
		}
		open := make([]map[string]any, 0, len(p.OpenAttempts))
		for _, a := range p.OpenAttempts {
			open = append(open, AttemptJSON(a))
		}
		out = append(out, map[string]any{fieldLane: p.Lane, "eligible_count": p.EligibleCount, "counts": countsJSON(p.Counts), "next": next, "open_attempts": open})
	}
	return map[string]any{"lanes": out}
}

// countsJSON is C-17's counts for one lane; the oldest age is null when nothing is ready.
func countsJSON(c ops.LaneCounts) map[string]any {
	var age any
	if c.OldestReadySecs != nil {
		age = *c.OldestReadySecs
	}
	return map[string]any{
		"ready": c.Ready, "waiting": c.Waiting, fieldClaimed: c.Claimed, "needs_owner": c.NeedsOwner, "oldest_ready_age_seconds": age,
	}
}

// DecodeQueueClaim reads queue.claim's arguments by name, the same on REST (the body) and MCP:
// lane, include_accepted, task, holder, worker_label, session_ref and model, and the bundle's
// max_bytes and format, which it returns beside the claim.
func DecodeQueueClaim(body map[string]any) (ops.QueueClaim, string, error) {
	var in ops.QueueClaim
	format := ""
	texts := map[string]**string{
		fieldLane: &in.Lane, fieldTask: &in.Task, "holder": &in.Holder, fieldWorkerLabel: &in.WorkerLabel,
		fieldSessionRef: &in.SessionRef, fieldModel: &in.Model, fieldReason: &in.Reason,
	}
	var bad []domain.FieldProblem
	for name, v := range body {
		switch name {
		case "include_accepted":
			b, ok := v.(bool)
			in.IncludeAccepted = b
			bad = append(bad, wrongType(name, ok || v == nil, mustBeBool)...)
		case "max_bytes":
			n, ok := v.(float64)
			in.MaxBytes = int(n)
			bad = append(bad, wrongType(name, ok && n == float64(int(n)), "must be a whole number of bytes")...)
		case fieldFormat:
			s, ok := v.(string)
			format = s
			bad = append(bad, wrongType(name, ok && (s == FormatJSON || s == FormatBrief), "must be json or brief")...)
		default:
			p, known := texts[name]
			s, isText := v.(string)
			switch {
			case !known:
				bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: ops.OpQueueClaim + " takes lane, include_accepted, task, holder, worker_label, session_ref, model, max_bytes, format and reason"})
			case isText:
				*p = &s
			case v != nil:
				bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
			}
		}
	}
	in.CutBundle = cutJSON
	if format == FormatBrief {
		in.CutBundle = cutBrief
	}
	return in, format, refusal(bad)
}

// DecodeAttemptCall reads attempt.start's or attempt.heartbeat's arguments beside the attempt:
// start takes worker_label, session_ref and model; heartbeat takes progress_note.
func DecodeAttemptCall(op, attempt string, body map[string]any) (ops.AttemptCall, error) {
	in := ops.AttemptCall{Attempt: attempt}
	into := map[string]**string{fieldWorkerLabel: &in.WorkerLabel, fieldSessionRef: &in.SessionRef, fieldModel: &in.Model, fieldReason: &in.Reason}
	takes := "worker_label, session_ref, model and reason"
	if op == ops.OpAttemptHeartbeat {
		into, takes = map[string]**string{"progress_note": &in.ProgressNote, fieldReason: &in.Reason}, "progress_note and reason"
	}
	return in, decodeTexts(op+" takes "+takes, body, into)
}

// DecodeAttemptRelease reads attempt.release's arguments beside the attempt: reason and force.
func DecodeAttemptRelease(attempt string, body map[string]any) (ops.AttemptRelease, error) {
	in := ops.AttemptRelease{Attempt: attempt}
	force, isBool := body["force"].(bool)
	in.Force = force
	bad := wrongType("force", isBool || body["force"] == nil, mustBeBool)
	delete(body, "force")
	if err := decodeTexts(ops.OpAttemptRelease+" takes reason and force", body, map[string]**string{fieldReason: &in.Reason}); err != nil {
		r, _ := domain.RefusalOf(err)
		bad = append(bad, r.Fields...)
	}
	return in, refusal(bad)
}

// DecodeAttemptNudge reads attempt.nudge's arguments beside the attempt: kind and note.
func DecodeAttemptNudge(attempt string, body map[string]any) (ops.AttemptNudge, error) {
	in := ops.AttemptNudge{Attempt: attempt}
	var kind *string
	err := decodeTexts(ops.OpAttemptNudge+" takes kind, note and reason", body, map[string]**string{"kind": &kind, "note": &in.Note, fieldReason: &in.Reason})
	if kind != nil {
		in.Kind = *kind // a missing kind is the core's refusal, after the capability check
	}
	return in, err
}

func decodeTexts(takes string, body map[string]any, into map[string]**string) error {
	var bad []domain.FieldProblem
	for name, v := range body {
		s, isText := v.(string)
		p, known := into[name]
		switch {
		case !known:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: takes})
		case !isText && v != nil:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
		case isText:
			*p = &s
		}
	}
	return refusal(bad)
}

func wrongType(name string, ok bool, problem string) []domain.FieldProblem {
	if ok {
		return nil
	}
	return []domain.FieldProblem{{Field: name, Code: domain.FieldWrongType, Problem: problem}}
}

func refusal(bad []domain.FieldProblem) error {
	if len(bad) == 0 {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: callNotValid, Fields: bad}
}

// ParseQueuePeek reads queue.peek's query: lane, include_accepted and limit.
func ParseQueuePeek(get func(string) string) (ops.QueuePeek, *ParamError) {
	var in ops.QueuePeek
	if l := get(fieldLane); l != "" {
		in.Lane = &l
	}
	switch get("include_accepted") {
	case "", "false":
	case "true":
		in.IncludeAccepted = true
	default:
		return in, &ParamError{Name: "include_accepted", Code: domain.FieldWrongType, Problem: mustBeBool}
	}
	if s := get(argLimit); s != "" {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return in, &ParamError{Name: argLimit, Code: domain.FieldWrongType, Problem: mustBeWhole}
		}
		in.Limit = int(n)
	}
	return in, nil
}
