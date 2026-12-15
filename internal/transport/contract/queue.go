package contract

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// queueOperations are the contracts of the queue and an attempt (04#6.1, 05#7.4, W4-01): the same
// answer on REST and MCP.
func queueOperations() []Operation {
	ok := http.StatusOK
	attempt := func() member { return req("attempt", described(id(), "The attempt's id, as the claim answered it.")) }
	text := func(name, about string) member { return opt(name, described(str(), about)) }
	why := func(about string) member { return text("reason", about) }
	session := []member{
		text("worker_label", "Where the work runs, such as a tab's name (A-2)."), text("session_ref", "The agent session doing the work."),
		text("model", "The model that does the work."),
	}
	claimArgs := append([]member{
		opt("lane", described(str(), "The lane to pull from; required unless task is named (CL-3).")),
		opt("include_accepted", described(boolean(), "Also take work from the lanes this lane accepts from, when its own has none (LN-2).")),
		opt("task", described(str(), "Claim this task by id or key instead of the next one (CL-3).")),
		opt("holder", described(str(), "The worker's actor handle, when a dispatcher claims for it (CL-5).")),
		opt("max_bytes", described(integer(), "The bundle's byte budget, as task.bundle's.")),
		opt("format", described(oneOfWords(transportJSON, transportBrief), "json (the default) or brief: the Markdown brief in place of the bundle.")),
		why("Why it is claimed (OP-7)."),
	}, session...)
	return []Operation{
		{Name: ops.OpQueueClaim, args: claimArgs, Result: Claim(), Status: http.StatusCreated},
		{Name: ops.OpQueuePeek, args: []member{
			opt("lane", described(str(), "The lane; every lane that gives claims when left out.")),
			opt("include_accepted", described(boolean(), "Count the lanes this lane accepts from too (LN-2).")),
			opt("limit", described(integer(), "Next tasks per lane: 5 by default, at most 20.")),
		}, Result: Peek(), Status: ok},
		{Name: ops.OpAttemptStart, args: append(append([]member{attempt()}, session...), why("Why the work starts (OP-7).")), Result: AttemptAnswer(), Status: ok},
		{Name: ops.OpAttemptHeartbeat, args: []member{
			attempt(), text("progress_note", "How it is going, one line of at most 500 characters."), why("The event's reason, when the call writes one (OP-7)."),
		}, Result: AttemptAnswer(), Status: ok},
		{Name: ops.OpAttemptFinish, args: finishArgs(attempt(), text), Result: FinishAnswer(), Status: ok},
		{Name: ops.OpAttemptGet, args: []member{attempt()}, Result: AttemptGot(), Status: ok},
		attemptListOp(),
		{Name: ops.OpAttemptNudge, args: []member{
			attempt(), req("kind", described(oneOfWords(ops.NudgeProbe, ops.NudgeNudge), "probe (are you there?) or nudge (continue).")),
			text("note", "What was sent, one line."), why("The event's reason when there is no note (OP-7)."),
		}, Result: AttemptAnswer(), Status: ok},
		{Name: ops.OpAttemptRelease, args: []member{
			attempt(), req("reason", described(str(), "Why the task goes back (T-07).")),
			opt("force", described(boolean(), "Take back a task another holds (F-1); needs produce.")),
		}, Result: AttemptAnswer(), Status: ok},
		{Name: ops.OpAttemptRecordUsage, args: usageArgs(attempt(), why), Result: RecordedAnswer(), Status: ok},
		{Name: ops.OpActorHold, args: []member{
			req("actor", described(str(), "The worker's actor handle.")),
			req("reason", described(str(), "Why the worker is held: a claim for it is refused with this (C-18).")),
		}, Result: Actor(), Status: ok},
		{Name: ops.OpActorUnhold, args: []member{req("actor", described(str(), "The worker's actor handle.")), why("Why the hold ends (OP-7).")}, Result: Actor(), Status: ok},
	}
}

// usageArgs are attempt.record_usage's members (02#10.3, C-19): each figure optional, none sent stays empty.
func usageArgs(attempt member, why func(string) member) []member {
	count := func(name, about string) member { return opt(name, described(integer(), about+" Not negative.")) }
	return []member{
		attempt,
		count("input_tokens", "Input tokens."), count("output_tokens", "Output tokens."), count("cache_read_tokens", "Tokens read from the cache."),
		count("cache_write_tokens", "Tokens written to the cache."),
		opt("cost_usd", described(str(), "The cost in US dollars as a plain decimal string, such as \"0.4120\"; leave it out when the work ran on a subscription: it is never zero.")),
		count("tool_calls", "Tool calls."), count("turns", "Turns."), count("active_seconds", "Seconds the agent spent working, as it reports them."),
		opt("usage_detail", described(&Schema{Type: typeObject}, "Anything else the agent kind reports, an object.")),
		why("The event's reason (OP-7)."),
	}
}

// usageMembers are an attempt's usage as it reads back (02#10.3): each null until recorded.
func usageMembers() []member {
	return []member{
		maybe("input_tokens", integer()), maybe("output_tokens", integer()), maybe("cache_read_tokens", integer()),
		maybe("cache_write_tokens", integer()), maybe("cost_usd", str()), maybe("tool_calls", integer()), maybe("turns", integer()),
		maybe("active_seconds", integer()), maybe("usage_detail", &Schema{Type: typeObject}),
	}
}

// RecordedAttempt is an attempt whose usage attempt.record_usage wrote: usage is mostly recorded after
// the finish, so the result fields are on it too, each null when not there.
func RecordedAttempt() *Schema {
	s := func(name string) member { return maybe(name, str()) }
	more := append([]member{
		s("summary"), maybe("changed", listOf(&Schema{Type: typeObject})), maybe("commits", listOf(&Schema{Type: typeObject})),
		s("verified"), maybe("findings", listOf(str())), s("next"), s("result_raw"),
	}, usageMembers()...)
	return attemptView(more...)
}

// RecordedAnswer is attempt.record_usage's answer: the attempt answer with the usage on the attempt.
func RecordedAnswer() *Schema {
	s := AttemptAnswer()
	s.Properties["attempt"] = RecordedAttempt()
	return s
}

// finishArgs are attempt.finish's members (04#6.1): the outcome, the result fields of 02#10.2, what
// a blocked task waits for and the reason (08#7.2 REASON).
func finishArgs(attempt member, text func(name, about string) member) []member {
	line := func(about string) *Schema { return described(str(), about) }
	file := object("A file the work touched.", maybe("repo", str()), req("path", line("The file's path in its repository.")), maybe("note", str()))
	commit := object("A commit the work made.", maybe("repo", str()), req("sha", line("The commit's id.")), maybe("url", str()), maybe("title", str()))
	return []member{
		attempt,
		req("outcome", described(oneOfWords(string(domain.OutcomeDone), string(domain.OutcomePartial), string(domain.OutcomeBlocked), string(domain.OutcomeFailed)),
			"done: done, or in_review when review is required; partial, blocked, failed: blocked (T-15 to T-17).")),
		req("summary", line("What is now true, in a sentence or two (R-1).")),
		opt("changed", described(nullable(listOf(file)), "Files touched; [] says none, left out: not reported.")),
		opt("commits", described(nullable(listOf(commit)), "The commits made; [] says none.")),
		text("verified", "The commands run and what they showed; done needs it when the task names a verification (R-2)."),
		opt("findings", described(nullable(listOf(str())), "What the next reader should know, one item each.")),
		text("next", "The recommended next task, if any."),
		text("result_raw", "The result file exactly as written (08#7.2)."),
		text("blocked_on", "What a blocked task waits for; not with done."),
		text("reason", "Why (08#7.2 REASON): the task's status_note, one line."),
	}
}

// attemptListOp is attempt.list's contract (04#7, FX-25): each filter any of its values (REST repeats
// or separates by commas, MCP takes a list), the order and a page.
func attemptListOp() Operation {
	both := func(name string, s func() *Schema, about string) []member {
		return []member{
			{name: name, schema: described(s(), about+" Any of: repeat it or separate values with commas."), only: domain.SurfaceAPI},
			{name: name, schema: described(listOf(s()), about+" Any of them."), only: domain.SurfaceMCP},
		}
	}
	words := func(vs ...string) func() *Schema { return func() *Schema { return oneOfWords(vs...) } }
	var args []member
	text := str
	for _, f := range []struct {
		name  string
		s     func() *Schema
		about string
	}{
		{"task", text, "Of these tasks, by id or key."},
		{"holder", text, "Held by these actors, by handle."},
		{"claimed_by", text, "Claimed by these actors, by handle (FX-25)."},
		{"lane", text, "Claimed from these lanes."},
		{"state", func() *Schema { return enumOf("attempt_state") }, "In these states."},
		{"outcome", func() *Schema { return enumOf("attempt_outcome") }, "Ended with these outcomes."},
		{
			"lease_state", words(string(domain.LeaseLive), string(domain.LeaseLate), string(domain.LeaseExpired), string(domain.LeaseStopped), string(domain.LeaseNone)),
			"With these lease states now; late is no heartbeat for lease.late_after_seconds.",
		},
	} {
		args = append(args, both(f.name, f.s, f.about)...)
	}
	args = append(args, opt("order", described(oneOfWords(ops.AttemptOrderHeartbeat, ops.AttemptOrderClaimed),
		"last_heartbeat_at (the default: the last heartbeat, else the claim) or claimed_at; oldest first, ties by id.")))
	return Operation{
		Name: ops.OpAttemptList, args: append(args, page()...), Result: Items(AttemptView()), Status: http.StatusOK,
		Tool: object("A page of attempts, oldest heartbeat first.", req("items", listOf(AttemptView())),
			opt("next_cursor", described(str(), "Present when more follow: pass it as cursor.")), opt("truncated", described(boolean(), "The page ended early to stay within 32 KB."))),
	}
}

// AttemptGot is attempt.get's answer: the attempt and its task.
func AttemptGot() *Schema {
	s := AttemptView()
	s.Properties["task"] = taskStanding()
	s.PropertyOrder = append(s.PropertyOrder, "task")
	s.Required = append(s.Required, "task")
	return s
}

// The two forms of a claim's bundle (FX-22).
const (
	transportJSON  = "json"
	transportBrief = "brief"
)

// AttemptView is an attempt as 05#6 shows it, without the result fields: only attempt.finish's
// answer carries them (FinishedAttempt), so the other tools' schemas stay within 05#9.1's budget.
func AttemptView() *Schema { return attemptView() }

// attemptView is AttemptView with more members after its own.
func attemptView(more ...member) *Schema {
	s, t := func(name string) member { return maybe(name, str()) }, func(name string) member { return maybe(name, when()) }
	members := []member{
		req("id", id()), req("task_id", id()), req("number", integer()), req("state", enumOf("attempt_state")),
		maybe("outcome", enumOf("attempt_outcome")), req("holder", str()), req("claimed_by", str()), req("lane", str()),
		req("task_lane", str()), s("worker_label"), s("session_ref"), s("agent_kind"), s("model"), req("claimed_at", when()),
		t("started_at"), t("lease_expires_at"), req("lease_state", oneOfWords(string(domain.LeaseLive), string(domain.LeaseLate),
			string(domain.LeaseExpired), string(domain.LeaseStopped), string(domain.LeaseNone))),
		req("heartbeat_seconds", integer()), t("last_heartbeat_at"), req("heartbeat_count", integer()), s("progress_note"),
		t("progress_at"), req("nudge_count", integer()), t("last_nudge_at"), t("ended_at"), s("ended_by"), s("end_note"),
	}
	return object("An attempt: one consumer's try at a task (02#10.1).", append(members, more...)...)
}

func lease() *Schema {
	return nullable(object("The lease to keep (CL-4), null once the attempt has none.",
		req("expires_at", when()), req("heartbeat_seconds", integer()), req("late_after_seconds", integer())))
}

func taskStanding() *Schema {
	return object("The task's identity and where it stands.",
		req("id", id()), req("key", str()), req("status", enumOf("status")), maybe("status_reason", enumOf("status_reason")),
		req("version", integer()), req("last_event_seq", integer()))
}

// Claim is queue.claim's answer: claimed false with what waits, or the attempt, task, lease and bundle.
func Claim() *Schema {
	return object("The claim, or claimed false when nothing can be claimed (not an error).",
		req("claimed", boolean()), opt("eligible_count", integer()),
		opt("waiting", described(&Schema{Type: typeObject, AdditionalProperties: integer()}, "Ready tasks that cannot be claimed yet, by why.")),
		opt("accepted", boolean()), opt("attempt", AttemptView()), opt("task", taskStanding()), opt("lease", lease()),
		opt("notices", listOf(&Schema{Type: typeObject})), opt("bundle", described(&Schema{Type: typeObject}, "The context bundle (task.bundle).")),
		opt("brief", described(str(), "The Markdown brief, with format brief.")))
}

// FinishedAttempt is an attempt with the result attempt.finish stored (02#10.2): a list is null
// when it was not reported.
func FinishedAttempt() *Schema {
	s := func(name string) member { return maybe(name, str()) }
	return attemptView(req("summary", str()), maybe("changed", listOf(&Schema{Type: typeObject})),
		maybe("commits", listOf(&Schema{Type: typeObject})), s("verified"), maybe("findings", listOf(str())), s("next"), s("result_raw"))
}

// FinishAnswer is attempt.finish's answer: the attempt answer with the result on the attempt.
func FinishAnswer() *Schema {
	s := AttemptAnswer()
	s.Properties["attempt"] = FinishedAttempt()
	return s
}

// AttemptAnswer is an attempt operation's answer (04#6.1).
func AttemptAnswer() *Schema {
	return object("The attempt, its task and the lease.",
		req("attempt", AttemptView()), req("task", taskStanding()), req("lease", lease()),
		req("notices", listOf(&Schema{Type: typeObject})), req("revived", described(boolean(), "The call revived an expired attempt (CL-10).")))
}

// Peek is queue.peek's answer: one entry a lane.
func Peek() *Schema {
	row := object("A task a claim would take.", req("id", id()), req("key", str()), req("title", str()),
		req("priority", enumOf("priority")), maybe("lane", str()))
	return object("Each lane's queue.", req("lanes", listOf(object("One lane's queue.",
		req("lane", str()), req("eligible_count", integer()), req("counts", object("Tasks in the lane by where they stand (C-17).",
			req("ready", integer()), req("waiting", integer()), req("claimed", integer()), req("needs_owner", integer()),
			maybe("oldest_ready_age_seconds", integer()))), req("next", listOf(row)), req("open_attempts", listOf(AttemptView()))))))
}
