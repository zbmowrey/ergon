package ops_test

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// update sends task.update for a filed task, or one that is not there: good fields and bad, the
// owner's words set, changed or cleared, by an agent or the owner, with or without the version
// read. An accepted change writes one event and moves the version by one; no change writes nothing.
func (m *model) update(rt *rapid.T) {
	c := caller(rt)
	if sometimes(rt, 5, "as the owner") {
		c.ActorID = domain.OwnerActorID()
	}
	in, i := m.updateInput(rt)
	m.actorsKnown(rt)
	want := m.expectUpdate(c, in, i)
	before := m.written()
	got, err := m.h.UpdateTask(context.Background(), c, in)
	switch {
	case want != "":
		refusedWith(rt, "task.update", err, want)
		m.nothingWritten(rt, before, "a refused task.update")
	case err != nil:
		rt.Fatalf("task.update of %+v was refused: %v", in, err)
	case len(got.Changed) == 0:
		m.nothingWritten(rt, before, "a task.update that changed nothing")
	default:
		m.updated(rt, before, i, got)
	}
}

// updateInput draws the call and the place in m.tasks of the task it names (-1: none).
func (m *model) updateInput(rt *rapid.T) (ops.TaskUpdate, int) {
	in, i := ops.TaskUpdate{Task: "ERG-404", Fields: domain.Input{}}, -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	if held := m.heldType(rt, &in); held >= 0 {
		return in, held
	}
	for _, f := range [][2]string{{"title", "a b"}, {"priority", "low high nope"}, {"owner_words", "words other"}, {"status", "done"}, {"no_such_field", "x"}} {
		if sometimes(rt, 3, "with "+f[0]) {
			in.Fields[f[0]] = rapid.SampledFrom(strings.Fields(f[1])).Draw(rt, f[0])
		}
	}
	if sometimes(rt, 6, "clearing owner_words") {
		in.Fields["owner_words"] = nil
	}
	if sometimes(rt, 4, "with a lane") {
		in.Fields["lane"] = rapid.SampledFrom(append(slices.Sorted(maps.Keys(m.lanes)), "nope")).Draw(rt, "lane")
	}
	if sometimes(rt, 4, "with a goal") {
		in.Fields["goal"] = rapid.SampledFrom([]string{"the goal", "another goal"}).Draw(rt, "goal")
	}
	if sometimes(rt, 4, "with an agent kind") {
		in.Fields["agent_kind"] = rapid.SampledFrom([]string{"test", "claude-code", "codex", "nope"}).Draw(rt, "agent kind")
	}
	if sometimes(rt, 4, "with a type") {
		in.Fields["type"] = rapid.SampledFrom([]string{"bug", "group"}).Draw(rt, "type")
	}
	laterFields(rt, in.Fields)
	if i >= 0 && !m.hasChild(m.tasks[i].ID, false) {
		m.withParent(rt, in.Fields)
	}
	if sometimes(rt, 8, "without the version") {
		return in, i
	}
	v := int64(1)
	if i >= 0 {
		v = m.tasks[i].Version - rapid.Int64Range(0, 1).Draw(rt, "versions behind")
	}
	in.ExpectedVersion = &v
	return in, i
}

// heldType now and then makes in a change of a held task's type alone, and returns the task's place, else
// -1: with the other fields beside it, it is drawn too rarely to test PC-3.
func (m *model) heldType(rt *rapid.T, in *ops.TaskUpdate) int {
	held := slices.IndexFunc(m.tasks, func(t domain.Task) bool { return t.CurrentAttemptID != nil })
	if held < 0 || !sometimes(rt, 3, "only the type of a held task") {
		return -1
	}
	in.Task, in.ExpectedVersion = m.tasks[held].Key, new(m.tasks[held].Version)
	in.Fields["type"] = rapid.SampledFrom([]string{"bug", "group"}).Draw(rt, "type")
	return held
}

// expectUpdate is the refusal the call must get, in the pipeline's order, or "" for none.
func (m *model) expectUpdate(c domain.Caller, in ops.TaskUpdate, i int) domain.Code {
	if c.ActorID == uuid.Nil {
		return domain.CodeForbidden
	}
	if r, ok := domain.RefusalOf(domain.CheckInput(in.Fields, domain.WriterProducer)); ok {
		return r.Code
	}
	if r, ok := domain.RefusalOf(domain.RequireVersion(in.ExpectedVersion)); ok {
		return r.Code
	}
	if i < 0 {
		return domain.CodeNotFound
	}
	t := m.tasks[i]
	if r, ok := domain.RefusalOf(domain.CheckVersion(t.Version, in.ExpectedVersion)); ok {
		return r.Code
	}
	if r, ok := domain.RefusalOf(domain.CheckOwnerWords(&t, in.Fields, c.ActorID == domain.OwnerActorID())); ok {
		return r.Code
	}
	if code := timesRefusal(t, in.Fields); code != "" {
		return code
	}
	return cmp.Or(m.expectParent(t, in.Fields), expectGroup(t, in.Fields), m.expectRouting(c, t, in.Fields))
}

// expectGroup is PC-3 for a changed type: a task with an open attempt is not made a group.
func expectGroup(t domain.Task, in domain.Input) domain.Code {
	if in["type"] == string(domain.TypeGroup) && t.Type != domain.TypeGroup && t.CurrentAttemptID != nil {
		return domain.CodeTaskHeld
	}
	return ""
}

// expectRouting is what a changed agent_kind and lane must meet: an enabled agent has the kind
// (W2-34a), the lane takes tasks, and a guarded lane needs the owner's consent (LN-3); the owner
// holds admin.
func (m *model) expectRouting(c domain.Caller, t domain.Task, in domain.Input) domain.Code {
	if kind, ok := in["agent_kind"].(string); ok && (t.AgentKind == nil || *t.AgentKind != kind) && !m.kindKnown(kind) {
		return domain.CodeValidationFailed
	}
	lane, ok := in["lane"].(string)
	if !ok || (t.Lane != nil && *t.Lane == lane) {
		return ""
	}
	switch l, known := m.lanes[lane]; {
	case !known || l.ArchivedAt != nil:
		return domain.CodeValidationFailed
	case l.Guarded && c.ActorID != domain.OwnerActorID():
		return domain.CodeForbidden
	}
	return ""
}

// kindKnown says whether an enabled actor of the model has the agent kind.
func (m *model) kindKnown(kind string) bool {
	for _, a := range m.actors {
		if a.AgentKind != nil && *a.AgentKind == kind && a.DisabledAt == nil {
			return true
		}
	}
	return false
}

// lastOfBand says whether t sorts after every other task of its priority the model holds (OR-1, OR-3).
func (m *model) lastOfBand(t domain.Task) bool {
	return !slices.ContainsFunc(m.tasks, func(k domain.Task) bool { return k.ID != t.ID && k.Priority == t.Priority && k.Ordinal >= t.Ordinal })
}

// lapsed holds rule AP-3: a change to an approved contract clears the approval, and a ready task goes
// back to needs_owner (T-25); any other change keeps both.
func (m *model) lapsed(rt *rapid.T, was domain.Task, got ops.TaskUpdated) {
	want := domain.ApprovalLapses(&was, got.Changed)
	status := was.Status
	if was.Status == domain.StatusNeedsOwner && *was.StatusReason == domain.ReasonApproval && was.RequiresApproval && !got.Task.RequiresApproval && m.openBlocking(was.ID) == 0 {
		status = domain.StatusInbox
	}
	if was.Status == domain.StatusReady && got.Task.RequiresApproval && (want || !was.RequiresApproval) {
		want = was.ApprovedAt != nil
		status = domain.StatusNeedsOwner
	}
	if want != got.ApprovalCleared || (want && got.Task.ApprovedAt != nil) || got.Task.Status != status {
		rt.Fatalf("task.update of %+v answered %+v, approval cleared %v; AP-3 says %v", was, got.Task, got.ApprovalCleared, want)
	}
}

// updated holds an accepted change to one event and the next version, and the model takes it.
func (m *model) updated(rt *rapid.T, before written, i int, got ops.TaskUpdated) {
	after := m.written()
	if after.events != before.events+1 || after.signals != before.signals+1 || after.tasks != before.tasks {
		rt.Fatalf("task.update wrote %d events, %d signals and %d tasks for one change; want one event and one signal",
			after.events-before.events, after.signals-before.signals, after.tasks-before.tasks)
	}
	was := m.tasks[i]
	if changed := domain.Changed(&was, &got.Task); got.Task.Version != was.Version+1 || got.Task.LastEventSeq != after.events || !slices.Equal(changed, got.Changed) {
		rt.Fatalf("task.update answered version %d, last_event_seq %d, changed %v; want %d, %d, %v",
			got.Task.Version, got.Task.LastEventSeq, got.Changed, was.Version+1, after.events, changed)
	}
	m.lapsed(rt, was, got)
	if got.Task.Priority != was.Priority && !m.lastOfBand(got.Task) {
		rt.Fatalf("task.update to %s left ordinal %q, not after the band's last (OR-3)", got.Task.Priority, got.Task.Ordinal)
	}
	m.tasks[i] = got.Task
	m.events = append(m.events, modelEvent{task: was.ID, action: ops.OpTaskUpdate, entity: domain.EntityTask})
}
