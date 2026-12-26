package ops_test

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's queue and attempts (TS-2, W4-01): queue.claim takes the first eligible task of the
// one order (CL-1, CL-2) or the task named (CL-3); attempt.start, attempt.heartbeat and
// attempt.release are for the attempt's actors (CL-9), a heartbeat revives an expired attempt
// nobody took (CL-10), and a release by another needs force (F-1). queue.peek writes nothing.

// claimable are the model's tasks a claim for lanes may take at now, in pull order.
func (m *model) claimable(_ *rapid.T, lanes []string, kind *string, anyKind bool) []domain.Task {
	var out []domain.Task
	for _, t := range m.tasks {
		if t.DeletedAt == nil && t.Lane != nil && slices.Contains(lanes, *t.Lane) && (anyKind || domain.AgentKindFits(&t, kind)) &&
			len(domain.NotEligibleBecause(&t, m.eligibility(t), m.h.Clock.Now())) == 0 {
			out = append(out, t)
		}
	}
	order := domain.TaskSort{Key: domain.SortOrder}
	slices.SortFunc(out, func(a, b domain.Task) int { return order.Compare(order.PositionOf(a), order.PositionOf(b)) })
	return out
}

func (m *model) eligibility(t domain.Task) domain.EligibilityFacts {
	r := m.readyFacts(t)
	f := domain.EligibilityFacts{HasChildren: r.HasChildren, LaneArchived: r.LaneArchived}
	for _, l := range m.links {
		if l.From == t.ID && l.Kind == domain.LinkDependsOn {
			f.Dependencies = append(f.Dependencies, m.tasks[m.taskIndex(l.To)].Status)
		}
	}
	return f
}

func (m *model) taskIndex(id uuid.UUID) int {
	return slices.IndexFunc(m.tasks, func(t domain.Task) bool { return t.ID == id })
}

func (m *model) agentKind(rt *rapid.T, c domain.Caller) *string {
	for _, a := range m.actorsKnown(rt) {
		if a.ID == c.ActorID {
			return a.AgentKind
		}
	}
	return nil
}

func (m *model) laneOpen(key string) (domain.Lane, bool) {
	l, ok := m.lanes[key]
	return l, ok && l.ArchivedAt == nil
}

// claimableTask files a task of lane any that meets the ready rule and readies it, so claims and
// attempts get drawn often (a drawn task.create rarely makes one).
func (m *model) claimableTask(rt *rapid.T) {
	c := domain.Caller{ActorID: actorA, Surface: domain.SurfaceAPI, RequestID: "r"}
	n, review := len(m.tasks), sometimes(rt, 3, "handed in for review")
	m.send(rt, c, ops.TaskInput{Fields: domain.Input{"title": "work", "goal": "the goal", "lane": domain.LaneAny, "review_required": review}})
	if len(m.tasks) != n+1 {
		rt.Skip("the agent may not file")
	}
	before := m.written()
	got, err := m.h.ReadyTask(context.Background(), c, ops.TaskReady{Task: m.tasks[n].Key})
	if err != nil {
		rt.Skip("the agent may not ready it")
	}
	m.moved(rt, before, ops.OpTaskReady, n, got)
	if review {
		m.handIn(rt, c, n)
	}
}

func (m *model) claim(rt *rapid.T) {
	c := caller(rt)
	in := ops.QueueClaim{Lane: rapid.SampledFrom([]*string{new(domain.LaneAny), new("opus"), nil}).Draw(rt, "lane")}
	i := -2
	if in.Lane == nil || sometimes(rt, 4, "claim by id") {
		var ref string
		i, ref = m.drawTask(rt)
		in.Task = &ref
	}
	want, code := m.expectClaim(rt, c, in, i)
	before := m.written()
	got, err := m.h.ClaimTask(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpQueueClaim, before, code, err) {
		return
	}
	if want < 0 {
		if got.Claimed {
			rt.Fatalf("queue.claim %+v claimed %s; the model has nothing eligible", in, got.Task.Key)
		}
		m.nothingWritten(rt, before, "a claim of nothing")
		return
	}
	if !got.Claimed || got.Task.ID != m.tasks[want].ID || got.Task.Status != domain.StatusClaimed || got.Attempt.Attempt.Number != m.tasks[want].AttemptCount+1 {
		rt.Fatalf("queue.claim %+v answered %+v; want %s claimed", in, got, m.tasks[want].Key)
	}
	m.moved(rt, before, ops.OpQueueClaim, want, *got.Task)
	m.attempts = append(m.attempts, got.Attempt.Attempt.ID)
}

// expectClaim is the task the model expects a claim to take (-1: none), or the refusal's code.
func (m *model) expectClaim(rt *rapid.T, c domain.Caller, in ops.QueueClaim, i int) (int, domain.Code) {
	if code := m.admits(rt, c, domain.CapConsume); code != "" {
		return 0, code
	}
	kind := m.agentKind(rt, c)
	var lane domain.Lane
	if in.Lane != nil {
		var ok bool
		if lane, ok = m.laneOpen(*in.Lane); !ok {
			return 0, domain.CodeValidationFailed
		}
	}
	if in.Task == nil {
		next := m.claimable(rt, []string{lane.Key, domain.LaneAny}, kind, false)
		if len(next) == 0 {
			return -1, ""
		}
		return m.taskIndex(next[0].ID), ""
	}
	if i < 0 {
		return 0, domain.CodeNotFound
	}
	t := m.tasks[i]
	if t.CurrentAttemptID != nil {
		return 0, domain.CodeTaskHeld
	}
	because := domain.NotEligibleBecause(&t, m.eligibility(t), m.h.Clock.Now())
	if fits, _ := domain.LaneFits(t.Lane, lane, false); in.Lane != nil && !fits {
		because = append(because, domain.NotEligibleLane)
	}
	if len(because) > 0 || !domain.AgentKindFits(&t, kind) {
		return 0, domain.CodeNotEligible
	}
	return i, ""
}

func (m *model) peek(rt *rapid.T) {
	c := caller(rt)
	in := ops.QueuePeek{Lane: rapid.SampledFrom([]*string{new(domain.LaneAny), new("no-such-lane"), nil}).Draw(rt, "lane")}
	before := m.written()
	got, err := m.h.PeekQueue(context.Background(), c, in)
	m.nothingWritten(rt, before, ops.OpQueuePeek)
	code := m.admits(rt, c, domain.CapRead)
	if _, ok := m.laneOpen(deref(in.Lane)); code == "" && in.Lane != nil && !ok {
		code = domain.CodeValidationFailed
	}
	if code != "" {
		refusedWith(rt, ops.OpQueuePeek, err, code)
		return
	}
	if err != nil || len(got) == 0 {
		rt.Fatalf("queue.peek %+v answered %+v (error %v)", in, got, err)
	}
	for _, p := range got {
		if want := len(m.claimable(rt, []string{p.Lane, domain.LaneAny}, nil, true)); p.EligibleCount != want {
			rt.Fatalf("queue.peek of %s counts %d eligible; the model %d", p.Lane, p.EligibleCount, want)
		}
	}
}

// drawAttempt is one of the attempts claims made, with its row and its task's place in the model.
func (m *model) drawAttempt(rt *rapid.T) (domain.Attempt, int) {
	if len(m.attempts) == 0 {
		rt.Skip("no attempt yet")
	}
	id := rapid.SampledFrom(m.attempts).Draw(rt, "attempt")
	a, err := m.h.Store.Attempt(context.Background(), id)
	if err != nil {
		rt.Fatalf("attempt %s: %v", id, err)
	}
	return a, m.taskIndex(a.TaskID)
}

// staleAware is what a refused attempt call leaves written (CL-9, S-28 criterion 2): the first
// attempt_ended answer to one of the attempt's actors is an attempt.stale_call event on its task;
// any other refusal writes nothing.
func (m *model) staleAware(before written, code domain.Code, c domain.Caller, a domain.Attempt, i int) written {
	if code != domain.CodeAttemptEnded || !a.IsActor(c.ActorID) || a.StaleCallAt != nil {
		return before
	}
	m.events = append(m.events, modelEvent{task: a.TaskID, action: ops.OpAttemptStaleCall, entity: domain.EntityAttempt})
	m.tasks[i].LastEventSeq = int64(len(m.events))
	return written{events: before.events + 1, tasks: before.tasks, signals: before.signals + 1}
}

// attemptCode is the code an attempt call is refused with before its own rules, or "".
func (m *model) attemptCode(rt *rapid.T, c domain.Caller, a domain.Attempt, i int, revives bool) domain.Code {
	switch {
	case m.admits(rt, c, domain.CapRead) != "", !a.IsActor(c.ActorID):
		return domain.CodeForbidden
	case !a.Open() && (!revives || !a.Revivable(&m.tasks[i])):
		return domain.CodeAttemptEnded
	}
	return ""
}

func (m *model) attemptStart(rt *rapid.T) {
	c := caller(rt)
	a, i := m.drawAttempt(rt)
	code := m.attemptCode(rt, c, a, i, false)
	before := m.written()
	got, err := m.h.StartAttempt(context.Background(), c, ops.AttemptCall{Attempt: a.ID.String()})
	if m.refusedMove(rt, ops.OpAttemptStart, m.staleAware(before, code, c, a, i), code, err) {
		return
	}
	if a.State != domain.AttemptClaimed {
		m.nothingWritten(rt, before, "starting a running attempt")
		return
	}
	if got.Task.Status != domain.StatusInProgress || got.Attempt.Attempt.State != domain.AttemptRunning {
		rt.Fatalf("attempt.start answered %+v", got)
	}
	m.moved(rt, before, ops.OpAttemptStart, i, *got.Task)
}

func (m *model) heartbeat(rt *rapid.T) {
	c := caller(rt)
	a, i := m.drawAttempt(rt)
	in := ops.AttemptCall{Attempt: a.ID.String(), ProgressNote: rapid.SampledFrom([]*string{nil, new("half way")}).Draw(rt, "note")}
	parent := m.tasks[i].Type == domain.TypeGroup || m.hasChild(a.TaskID, false)
	code := m.attemptCode(rt, c, a, i, !parent) // a parent is worked through its children (PC-2)
	before := m.written()
	wasLate := a.Open() && a.LeaseStateAt(m.h.Clock.Now(), 10*time.Minute) == domain.LeaseLate // lease.late_after_seconds
	got, err := m.h.Heartbeat(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpAttemptHeartbeat, m.staleAware(before, code, c, a, i), code, err) {
		return
	}
	switch {
	case a.State == domain.AttemptWaiting:
		m.nothingWritten(rt, before, "a heartbeat while waiting for the owner (CL-7)")
	case !a.Open():
		if !got.Revived || got.Task.CurrentAttemptID == nil || *got.Task.CurrentAttemptID != a.ID {
			rt.Fatalf("a heartbeat on an expired attempt nobody took answered %+v; want it revived (CL-10)", got)
		}
		m.moved(rt, before, ops.OpAttemptHeartbeat, i, *got.Task)
	case in.ProgressNote != nil:
		m.oneEvent(rt, before, ops.OpAttemptHeartbeat, domain.EntityAttempt)
		m.events[len(m.events)-1].task = a.TaskID
		m.tasks[i].LastEventSeq = int64(len(m.events))
	case wasLate: // 06#4.3: the one beat, a signal with no event
		if after := m.written(); after.events != before.events || after.tasks != before.tasks || after.signals != before.signals+1 {
			rt.Fatalf("a heartbeat from late to live wrote %+v after %+v; want one signal and no event", after, before)
		}
	default:
		m.nothingWritten(rt, before, "a heartbeat with no note (E-5)")
	}
}

// nudge is attempt.nudge (CL-12): for the dispatcher that claimed the attempt or its holder, with a
// kind of probe or nudge; it counts one and writes one event, and changes no task.
func (m *model) nudge(rt *rapid.T) {
	c := caller(rt)
	a, i := m.drawAttempt(rt)
	in := ops.AttemptNudge{Attempt: a.ID.String(), Kind: rapid.SampledFrom([]string{"probe", "nudge", "nudge", "shout", ""}).Draw(rt, "kind")}
	var code domain.Code
	switch {
	case m.admits(rt, c, domain.CapDispatch) != "":
		code = domain.CodeForbidden
	case in.Kind != "probe" && in.Kind != "nudge":
		code = domain.CodeValidationFailed
	case !a.IsActor(c.ActorID):
		code = domain.CodeForbidden
	case !a.Open():
		code = domain.CodeAttemptEnded
	}
	before := m.written()
	got, err := m.h.NudgeAttempt(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpAttemptNudge, before, code, err) {
		return
	}
	if got.Attempt.Attempt.NudgeCount != a.NudgeCount+1 || got.Attempt.Attempt.LastNudgeAt == nil || got.Task.Version != m.tasks[i].Version {
		rt.Fatalf("attempt.nudge answered %+v after %d nudges", got, a.NudgeCount)
	}
	m.oneEvent(rt, before, ops.OpAttemptNudge, domain.EntityAttempt)
	m.events[len(m.events)-1].task = a.TaskID
	m.tasks[i].LastEventSeq = int64(len(m.events))
}

// recordUsage is attempt.record_usage (C-19): any figures sent are stored on the attempt, open or
// ended, for its actors or a Producer; figures not sent stay as they were; the same figures again
// write nothing; a negative or malformed one is refused.
func (m *model) recordUsage(rt *rapid.T) {
	c := caller(rt)
	a, i := m.drawAttempt(rt)
	count := func(label string) *int64 {
		return rapid.SampledFrom([]*int64{nil, nil, new(int64(12)), new(int64(12)), new(int64(7)), new(int64(-1))}).Draw(rt, label)
	}
	in := ops.AttemptUsage{
		Attempt: a.ID.String(), InputTokens: count("input"), OutputTokens: count("output"), Turns: count("turns"),
		CostUSD: rapid.SampledFrom([]*string{nil, nil, new("0.4120"), new("0.412"), new("1"), new("-2"), new("abc")}).Draw(rt, "cost"),
	}
	var code domain.Code
	switch {
	case m.admits(rt, c, domain.CapRead) != "":
		code = domain.CodeForbidden
	case codeOf(domain.CheckUsage(in.Usage)) != "":
		code = domain.CodeValidationFailed
	case !a.IsActor(c.ActorID) && m.admits(rt, c, domain.CapProduce) != "":
		code = domain.CodeForbidden
	}
	want := a
	changed := code == "" && want.Record(in.Usage)
	before := m.written()
	got, err := m.h.RecordUsage(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpAttemptRecordUsage, before, code, err) {
		return
	}
	if !reflect.DeepEqual(got.Attempt.Attempt.Usage, want.Usage) || got.Task.Version != m.tasks[i].Version {
		rt.Fatalf("attempt.record_usage answered %+v; want the usage %+v", got.Attempt.Attempt.Usage, want.Usage)
	}
	if !changed {
		m.nothingWritten(rt, before, "usage the attempt has")
		return
	}
	m.oneEvent(rt, before, ops.OpAttemptRecordUsage, domain.EntityAttempt)
	m.events[len(m.events)-1].task = a.TaskID
	m.tasks[i].LastEventSeq = int64(len(m.events))
}

// attemptReads is attempt.get and attempt.list of one drawn attempt (W4-05): a read writes nothing; the
// get answers that attempt and its task; the list of its task holds it once, in its state, and its
// lease state is none exactly when it has ended.
func (m *model) attemptReads(rt *rapid.T) {
	c := caller(rt)
	a, i := m.drawAttempt(rt)
	before := m.written()
	got, getErr := m.h.GetAttempt(context.Background(), c, a.ID.String())
	page, listErr := m.h.ListAttempts(context.Background(), c, ops.AttemptList{Tasks: []string{m.tasks[i].ID.String()}, Limit: 200})
	m.nothingWritten(rt, before, "attempt.get and attempt.list")
	if code := m.admits(rt, c, domain.CapRead); code != "" {
		refusedWith(rt, ops.OpAttemptGet, getErr, code)
		refusedWith(rt, ops.OpAttemptList, listErr, code)
		return
	}
	if getErr != nil || listErr != nil || got.Attempt.Attempt.ID != a.ID || got.Task.ID != a.TaskID || got.Attempt.Attempt.State != a.State {
		rt.Fatalf("attempt.get of %s answered %+v (errors %v, %v)", a.ID, got, getErr, listErr)
	}
	found := 0
	for _, v := range page.Attempts {
		if v.Attempt.TaskID != a.TaskID {
			rt.Fatalf("attempt.list of one task answered an attempt of another: %+v", v)
		}
		if v.Attempt.ID == a.ID {
			found++
			if (v.LeaseState == domain.LeaseNone) != !a.Open() {
				rt.Fatalf("attempt %s is open %v but its lease state is %s", a.ID, a.Open(), v.LeaseState)
			}
		}
	}
	if found != 1 {
		rt.Fatalf("attempt.list of its task holds attempt %s %d times", a.ID, found)
	}
}

func (m *model) release(rt *rapid.T) {
	c := caller(rt)
	a, i := m.drawAttempt(rt)
	in := ops.AttemptRelease{Attempt: a.ID.String(), Reason: m.reasonDraw(rt), Force: rapid.Bool().Draw(rt, "force")}
	code := m.expectRelease(rt, c, a, i, in)
	before := m.written()
	got, err := m.h.ReleaseAttempt(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpAttemptRelease, m.staleAware(before, code, c, a, i), code, err) {
		return
	}
	want := domain.StatusReady
	if m.tasks[i].Status == domain.StatusNeedsOwner { // Q-4: it stays waiting, to go to ready
		want = domain.StatusNeedsOwner
	}
	if got.Task.Status != want || got.Task.CurrentAttemptID != nil || got.Attempt.Attempt.Open() ||
		(want == domain.StatusNeedsOwner && deref(got.Task.ResumeStatus) != domain.StatusReady) {
		rt.Fatalf("attempt.release answered %+v", got)
	}
	m.moved(rt, before, ops.OpAttemptRelease, i, *got.Task)
}

func (m *model) expectRelease(rt *rapid.T, c domain.Caller, a domain.Attempt, _ int, in ops.AttemptRelease) domain.Code {
	switch {
	case m.admits(rt, c, domain.CapRead) != "":
		return domain.CodeForbidden
	case in.Reason == nil || codeOf(domain.CheckReason(in.Reason)) != "":
		return domain.CodeValidationFailed
	case !a.IsActor(c.ActorID) && m.admits(rt, c, domain.CapProduce) != "":
		return domain.CodeForbidden
	case !a.Open():
		return domain.CodeAttemptEnded
	case !a.IsActor(c.ActorID) && !in.Force:
		return domain.CodeTaskHeld
	}
	return ""
}

// finish is attempt.finish (W4-04): the attempt's actors hand in an outcome and a summary; the task
// goes to done (in_review when review is required) or blocked (T-15 to T-17), a claimed attempt
// starting by itself and an expired one nobody took reviving (CL-10).
func (m *model) finish(rt *rapid.T) {
	c := caller(rt)
	a, i := m.drawAttempt(rt)
	in := ops.AttemptFinish{
		Attempt: a.ID.String(), Outcome: rapid.SampledFrom([]*string{new("done"), new("partial"), new("blocked"), new("failed"), new("released"), nil}).Draw(rt, "outcome"),
		Summary:  rapid.SampledFrom([]*string{new("it works"), new("it works"), nil}).Draw(rt, "summary"),
		Verified: rapid.SampledFrom([]*string{nil, new("go test ./...: ok")}).Draw(rt, "verified"), Reason: m.reasonDraw(rt),
	}
	code := m.expectFinish(rt, c, a, i, in)
	before := m.written()
	got, err := m.h.FinishAttempt(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpAttemptFinish, m.staleAware(before, code, c, a, i), code, err) {
		return
	}
	want := domain.StatusBlocked
	if *in.Outcome == "done" {
		want = domain.StatusDone
		if m.tasks[i].ReviewRequired {
			want = domain.StatusInReview
		}
	}
	if got.Task.Status != want || got.Task.CurrentAttemptID != nil || got.Attempt.Attempt.Open() || *got.Attempt.Attempt.Summary != *in.Summary {
		rt.Fatalf("attempt.finish %s answered %+v; want the task %s and the attempt ended with its summary", *in.Outcome, got, want)
	}
	m.finished(rt, before, a, i, *got.Task)
}

// finished holds a finish to its events, one per row the task took (W4-04a): a revival
// (attempt.heartbeat, T-10) when the attempt had expired, a start (T-06) when it had not started,
// then the finish, each at the task's next version.
func (m *model) finished(rt *rapid.T, before written, a domain.Attempt, i int, got domain.Task) {
	var steps []string
	if !a.Open() {
		steps = append(steps, ops.OpAttemptHeartbeat)
	}
	if a.StartedAt == nil {
		steps = append(steps, ops.OpAttemptStart)
	}
	steps = append(steps, ops.OpAttemptFinish)
	n := int64(len(steps))
	if after := m.written(); after.events != before.events+n || after.signals != before.signals+n || after.tasks != before.tasks {
		rt.Fatalf("attempt.finish wrote %d events and %d signals; want %v", after.events-before.events, after.signals-before.signals, steps)
	}
	for _, s := range steps {
		m.events = append(m.events, modelEvent{action: s, entity: domain.EntityTask, task: got.ID})
	}
	if was := m.tasks[i]; got.Version != was.Version+n || got.LastEventSeq != int64(len(m.events)) {
		rt.Fatalf("attempt.finish answered version %d, last_event_seq %d; want %d, %d", got.Version, got.LastEventSeq, was.Version+n, len(m.events))
	}
	m.tasks[i] = got
}

func (m *model) expectFinish(rt *rapid.T, c domain.Caller, a domain.Attempt, i int, in ops.AttemptFinish) domain.Code {
	switch {
	case m.admits(rt, c, domain.CapRead) != "":
		return domain.CodeForbidden
	case codeOf(domain.CheckResult(in.Outcome, domain.Result{Summary: in.Summary, Verified: in.Verified}, nil, in.Reason)) != "":
		return domain.CodeValidationFailed
	}
	if code := m.attemptCode(rt, c, a, i, true); code != "" {
		return code
	}
	if *in.Outcome == "done" && m.tasks[i].Verification != nil && in.Verified == nil {
		return domain.CodeEvidenceRequired
	}
	if *in.Outcome == "done" && !m.tasks[i].ReviewRequired && m.hasChild(a.TaskID, true) {
		return domain.CodeOpenChildren // PC-4
	}
	if m.tasks[i].Status == domain.StatusNeedsOwner { // its holder asked a blocking question (T-11): no finish until it is answered
		return domain.CodeInvalidTransition
	}
	return ""
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
