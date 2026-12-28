package ops

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TaskUpdate is what task.update takes: the task by id or key, the fields to change by name (nil
// clears one, OP-6), the version the caller read (OP-5, required by 04#5) and the event's reason.
type TaskUpdate struct {
	Task            string       `json:"task"`
	Fields          domain.Input `json:"fields"`
	ExpectedVersion *int64       `json:"expected_version,omitempty"`
	Reason          *string      `json:"reason,omitempty"`
}

// TaskUpdated is task.update's answer: the task as stored and the fields that changed, in table
// order (none when the input changed nothing, and then nothing was written).
type TaskUpdated struct {
	Task    domain.Task `json:"task"`
	Changed []string    `json:"changed"`
	// ApprovalCleared says the change lapsed the task's approval (AP-3).
	ApprovalCleared bool `json:"approval_cleared"`
}

// UpdateTask changes the named fields of one task over the field table (P2-j): one event with each
// changed field before and after, and the version up by one. Fields only Ergon sets are refused
// (OP-6); the owner's words are write-once for agents (CheckOwnerWords).
func (c *Core) UpdateTask(ctx context.Context, caller domain.Caller, in TaskUpdate) (TaskUpdated, error) {
	out, err := write(ctx, c, caller, writeOp[TaskUpdate, *TaskUpdated]{
		op: OpTaskUpdate, in: in, validate: checkTaskUpdate,
		body: underGraph(c, func(in TaskUpdate) bool { return names(in.Fields, fieldParentID) }, // null too: loops relies on it
			underOrder(c, func(in TaskUpdate) bool { return names(in.Fields, "priority") || names(in.Fields, fieldExternalRef) }, c.updateTask(caller))),
	})
	if err != nil {
		return TaskUpdated{}, err
	}
	return *out, nil
}

func checkTaskUpdate(in TaskUpdate) error {
	if err := domain.CheckInput(in.Fields, domain.WriterProducer); err != nil {
		return err
	}
	if err := domain.RequireVersion(in.ExpectedVersion); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

// updateTask answers a pointer whose task the effect names, so it gets the event's seq (record).
func (c *Core) updateTask(caller domain.Caller) func(context.Context, TaskUpdate, time.Time) (*TaskUpdated, []effect, error) {
	return func(ctx context.Context, in TaskUpdate, now time.Time) (*TaskUpdated, []effect, error) {
		before, err := c.taskToUpdate(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		if err = domain.CheckVersion(before.Version, in.ExpectedVersion); err != nil {
			return nil, nil, c.conflict(ctx, before.ID, *in.ExpectedVersion, err)
		}
		if err = domain.CheckOwnerWords(&before, in.Fields, caller.ActorID == domain.OwnerActorID() || caller.OnBehalfOf != ""); err != nil {
			return nil, nil, err
		}
		t := before
		changed, err := domain.SetFields(&t, in.Fields, domain.WriterProducer)
		if err != nil || len(changed) == 0 {
			return &TaskUpdated{Task: before, Changed: []string{}}, nil, err
		}
		cleared, err := c.settle(ctx, caller, before, &t, now)
		if err != nil {
			return nil, nil, err
		}
		changed = domain.Changed(&before, &t) // the ordinal too when OR-3 moved it, the approval when AP-3 cleared it
		t.Version, t.UpdatedAt, t.LastActivityAt = before.Version+1, now, now
		if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
			return nil, nil, err
		}
		out := &TaskUpdated{Task: t, Changed: changed, ApprovalCleared: cleared}
		return out, []effect{{event: updateEvent(&before, &t, in.Reason), task: &out.Task}}, nil
	}
}

// updateEvent is task.update's one event: each changed field, and the status move when AP-3 made one.
func updateEvent(before, t *domain.Task, reason *string) *domain.Event {
	e := &domain.Event{
		Action: OpTaskUpdate, Entity: domain.EntityTask, EntityID: t.ID,
		Changes: domain.TaskChanges(before, t), Reason: reason,
	}
	if t.Status != before.Status {
		e.FromStatus, e.ToStatus = &before.Status, &t.Status
	}
	return e
}

// lapse is rule AP-3 on a changed task: an approved, never claimed task whose goal, scope, allowed
// changes or lane changed loses its approval, and a ready one goes back to needs_owner to wait for
// the owner again (T-25). With passkeys on, domain.GuardApproval decides instead.
func lapse(t *domain.Task, lapses bool, now time.Time) error {
	if !lapses {
		return nil
	}
	t.ApprovedAt, t.ApprovedBy = nil, nil
	if t.Status != domain.StatusReady || !t.RequiresApproval {
		return nil
	}
	step, err := domain.Transit(t, domain.Move{Op: domain.OpTaskUpdate})
	if err == nil {
		domain.ApplyStep(t, step, now)
	}
	return err
}

// conflict adds to OP-5's refusal the task's fields changed since the version the caller sent
// (04#5's changed_fields), in table order.
func (c *Core) conflict(ctx context.Context, task uuid.UUID, since int64, refusal error) error {
	changed, err := c.changedSince(ctx, task, since)
	if err != nil {
		return err
	}
	r, _ := domain.RefusalOf(refusal)
	r.ChangedFields = []string{}
	for _, f := range domain.TaskFields() {
		if changed[f.Name] {
			r.ChangedFields = append(r.ChangedFields, f.Name)
		}
	}
	return r
}

// changedSince reads the task's own events and names the fields changed above version since.
func (c *Core) changedSince(ctx context.Context, task uuid.UUID, since int64) (map[string]bool, error) {
	through, err := c.ports.Events.HighWaterSeq(ctx)
	if err != nil {
		return nil, err
	}
	changed := map[string]bool{}
	entity := domain.EntityTask
	q := EventQuery{Through: through, TaskID: &task, Entity: &entity, Limit: PageMax}
	for {
		events, err := c.ports.Events.Events(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, e := range events {
			markChanged(changed, e, since)
		}
		if len(events) < q.Limit {
			return changed, nil
		}
		q.After = events[len(events)-1].Seq
	}
}

func markChanged(changed map[string]bool, e domain.Event, since int64) {
	if e.TaskVersion == nil || *e.TaskVersion <= since {
		return
	}
	for _, ch := range e.Changes {
		changed[ch.Field] = true
	}
}

// settle checks the changed task (updatable), when its priority changed puts it at the end of its
// new band (OR-3), and applies AP-3, reporting whether the approval was cleared.
func (c *Core) settle(ctx context.Context, caller domain.Caller, before domain.Task, t *domain.Task, now time.Time) (bool, error) {
	err := c.updatable(ctx, caller, before, *t, now)
	if err == nil && t.Priority != before.Priority {
		t.Ordinal, err = c.bandEnd(ctx, t.Priority)
	}
	if err != nil {
		return false, err
	}
	changed := domain.Changed(&before, t)
	lapses := domain.ApprovalLapses(t, changed)
	if c.ports.PasskeyRequired {
		if lapses, err = domain.GuardApproval(&before, t, changed); err != nil {
			return false, err
		}
	}
	if before.RequiresApproval && !t.RequiresApproval && t.Status == domain.StatusNeedsOwner && t.StatusReason != nil {
		// Cancelling an approval request requires an explicit ready even if the question came first.
		if t.ResumeStatus != nil && *t.ResumeStatus == domain.StatusReady {
			t.ResumeStatus = new(domain.StatusInbox)
		}
		if *t.StatusReason == domain.ReasonApproval {
			_, err = c.endWait(ctx, domain.OpTaskUpdate, t, now)
			return false, err
		}
	}
	// A new requirement gates ready work even when there is no prior approval to lapse.
	newlyRequired := !before.RequiresApproval && t.RequiresApproval && t.Status == domain.StatusReady
	err = lapse(t, lapses || newlyRequired, now)
	return before.ApprovedAt != nil && t.ApprovedAt == nil, err
}

// updatable is fileable for a changed task: a new external_ref is free, a new agent_kind is an
// agent's, a new lane takes tasks and, when guarded, the owner consents (LN-3).
func (c *Core) updatable(ctx context.Context, caller domain.Caller, before, after domain.Task, now time.Time) error {
	if err := c.reparent(ctx, before, after); err != nil {
		return err
	}
	if err := c.regroup(ctx, before, after); err != nil {
		return err
	}
	if newValue(before.ExternalRef, after.ExternalRef) {
		if err := c.refFree(ctx, after.ExternalRef); err != nil {
			return err
		}
	}
	if newValue(before.AgentKind, after.AgentKind) {
		if err := c.knownAgentKind(ctx, after.AgentKind); err != nil {
			return err
		}
	}
	if newValue(before.Lane, after.Lane) {
		l, err := c.routable(ctx, after.Lane)
		if err != nil {
			return err
		}
		if err = c.guardedMove(ctx, caller, l); err != nil {
			return err
		}
	}
	return c.addTags(ctx, after.Tags, now)
}

// newValue says whether after holds a value that before did not.
func newValue(before, after *string) bool {
	return after != nil && (before == nil || *before != *after)
}

// guardedMove is rule LN-3 for an existing task moved into lane l: a guarded lane needs admin, or
// relay on_behalf_of the owner (the pipeline has checked the relay, A-3); the event records the
// consent. Filing a new task into a guarded lane is allowed (task.create does not ask).
func (c *Core) guardedMove(ctx context.Context, caller domain.Caller, l domain.Lane) error {
	if !l.Guarded || caller.OnBehalfOf != "" {
		return nil
	}
	caps, err := c.Capabilities(ctx, caller)
	if err != nil || slices.Contains(caps, domain.CapAdmin) {
		return err
	}
	return &domain.RefusalError{
		Code: domain.CodeForbidden, Capability: domain.CapRelay,
		Detail: "lane " + l.Key + " is guarded: moving a task into it needs the owner's consent, admin or relay on_behalf_of the owner (LN-3)",
	}
}

// taskToUpdate is taskForUpdate with the lock that task.update's fields need.
func (c *Core) taskToUpdate(ctx context.Context, in TaskUpdate) (domain.Task, error) {
	if names(in.Fields, fieldExternalRef) {
		t, err := c.task(ctx, in.Task)
		if err == nil && !c.loops(ctx, t.ID, in.Fields) {
			err = c.ports.Tasks.LockTaskKey(ctx, t.ID)
		}
		if err != nil {
			return domain.Task{}, err
		}
	}
	return c.taskForUpdate(ctx, in.Task)
}

// loops says the fields put task t under a task below it, which reparent refuses (PC-1). It never
// writes external_ref, and with the lock for that it would wait for a child that waits for it.
func (c *Core) loops(ctx context.Context, t uuid.UUID, fields domain.Input) bool {
	id, ok := fields[fieldParentID].(uuid.UUID)
	if !ok {
		return false
	}
	parent, err := c.ports.Tasks.Task(ctx, id)
	if err == nil { // else reparent answers it
		err = c.placeUnder(ctx, t, parent, 0)
	}
	r, refused := domain.RefusalOf(err)
	return refused && r.Code == domain.CodeCycle
}

// taskForUpdate reads the task ref names under its row lock, with its key.
func (c *Core) taskForUpdate(ctx context.Context, ref string) (domain.Task, error) {
	t, err := c.task(ctx, ref)
	if err != nil {
		return domain.Task{}, err
	}
	locked, err := c.ports.Tasks.TaskForUpdate(ctx, t.ID)
	if errors.Is(err, ErrNotFound) {
		return domain.Task{}, noTask(ref)
	}
	locked.Key = t.Key
	return locked, err
}
