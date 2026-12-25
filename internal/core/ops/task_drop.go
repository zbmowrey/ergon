package ops

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskDrop closes a task that will not be worked (T-22, P-18).
const OpTaskDrop = domain.OpTaskDrop

// TaskDrop is what task.drop takes: the task by id or key, the resolution with the other task for
// duplicate and superseded, the reason, which a drop requires (E-4), force, which takes a held
// task from its holder (F-1), and cascade, which drops the open tasks below it too (PC-4).
type TaskDrop struct {
	Task    string           `json:"task"`
	Drop    domain.DropInput `json:"drop"`
	Reason  *string          `json:"reason,omitempty"`
	Force   bool             `json:"force,omitempty"`
	Cascade bool             `json:"cascade,omitempty"`
}

// Dropped is task.drop's answer: the task, and the tasks below it that cascade dropped, in the
// order dropped (deepest first).
type Dropped struct {
	domain.Task
	Cascaded []*domain.Task `json:"cascaded,omitempty"`
}

// DropTask moves a task from any open status to dropped with its resolution (T-22); nothing is
// deleted (PQ-2). duplicate and superseded relate it to the other task (02#7), with an event about
// the link after the one about the task, which carries the new version. With cascade the open tasks
// below it are dropped first with the same resolution and reason, all or none (decision ERG-2372).
func (c *Core) DropTask(ctx context.Context, caller domain.Caller, in TaskDrop) (Dropped, error) {
	d, err := write(ctx, c, caller, writeOp[TaskDrop, *Dropped]{
		op: OpTaskDrop, in: in,
		validate: func(in TaskDrop) error { return domain.CheckDrop(in.Drop, in.Reason) },
		body:     c.dropTask(caller),
	})
	if err != nil {
		return Dropped{}, err
	}
	return *d, nil
}

func (c *Core) dropTask(caller domain.Caller) func(context.Context, TaskDrop, time.Time) (*Dropped, []effect, error) {
	return func(ctx context.Context, in TaskDrop, now time.Time) (*Dropped, []effect, error) {
		return dropRun{c: c, caller: caller, in: in, now: now}.body(ctx)
	}
}

// dropRun is one run of task.drop's body.
type dropRun struct {
	c      *Core
	caller domain.Caller
	in     TaskDrop
	now    time.Time
}

func (r dropRun) body(ctx context.Context) (*Dropped, []effect, error) {
	if r.in.Drop.OtherTask != nil { // the graph lock comes before a task's (01#7.3)
		if err := r.c.ports.Links.LockGraph(ctx); err != nil {
			return nil, nil, err
		}
	}
	d, m, err := r.decided(ctx)
	if err != nil {
		return nil, nil, err
	}
	link, err := r.link(ctx, d)
	if err != nil {
		return nil, nil, err
	}
	var effects []effect
	for _, t := range d.Cascaded {
		below, belowErr := r.one(ctx, t, r.move(), nil)
		if belowErr != nil {
			return nil, nil, belowErr
		}
		effects = append(effects, below...)
	}
	named, err := r.one(ctx, &d.Task, m, link)
	return d, append(effects, named...), err
}

func (r dropRun) move() domain.Move {
	return domain.Move{Op: OpTaskDrop, Note: r.in.Reason, Resolution: r.in.Drop.Resolution}
}

// decided locks and reads the tasks the call drops, and decides that it may (T-22, F-1, PC-4). It
// returns them as they are, with the named task's move.
func (r dropRun) decided(ctx context.Context) (*Dropped, domain.Move, error) {
	d, m := &Dropped{}, r.move()
	var err error
	if r.in.Cascade {
		if d.Cascaded, err = r.c.lockBelow(ctx, r.in.Task); err != nil {
			return nil, m, err
		}
	}
	if d.Task, err = r.c.taskForUpdate(ctx, r.in.Task); err != nil {
		return nil, m, err
	}
	if err = r.c.forced(ctx, r.caller, &d.Task, &m, r.in.Force); err != nil {
		return nil, m, err
	}
	if _, err = domain.Transit(&d.Task, m); err != nil {
		return nil, m, err
	}
	if r.in.Cascade {
		return d, m, noneHeld(d.Cascaded)
	}
	return d, m, r.c.childrenClosed(ctx, d.ID)
}

// one drops t, which is locked, and withdraws its blocking questions (Q-7). Its effects are the
// event about the task, then the one about the drop's link, if any, then one for each question.
func (r dropRun) one(ctx context.Context, t *domain.Task, m domain.Move, link *domain.Event) ([]effect, error) {
	before := *t
	step, err := domain.Transit(&before, m)
	if err != nil {
		return nil, err
	}
	withdrawn, err := r.c.withdrawBlocking(ctx, OpTaskDrop, t.ID, m.Note, r.now)
	if err != nil {
		return nil, err
	}
	domain.ApplyStep(t, step, r.now)
	e, err := r.c.finishMove(ctx, r.caller.ActorID, moveDone{op: OpTaskDrop, before: &before, after: t, reason: m.Note, takes: true}, r.now)
	if err != nil {
		return nil, err
	}
	return eventEffects(t, append([]*domain.Event{e, link}, withdrawn...)...), nil
}

// lockBelow locks the task ref names and every open task below it, in id order (01#7.3), and
// returns those below, deepest first. It reads them again under the locks, and locks what was
// filed or moved there meanwhile, until a read finds nothing new.
func (c *Core) lockBelow(ctx context.Context, ref string) ([]*domain.Task, error) {
	root, err := c.task(ctx, ref)
	if err != nil {
		return nil, err
	}
	locked := map[uuid.UUID]bool{}
	for {
		below, err := c.openBelow(ctx, root.ID)
		if err != nil {
			return nil, err
		}
		ids := []uuid.UUID{root.ID}
		for _, t := range below {
			ids = append(ids, t.ID)
		}
		ids = slices.DeleteFunc(ids, func(id uuid.UUID) bool { return locked[id] })
		if len(ids) == 0 {
			return below, nil
		}
		slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		for _, id := range ids {
			if _, err := c.ports.Tasks.TaskForUpdate(ctx, id); err != nil {
				return nil, err
			}
			locked[id] = true
		}
	}
}

// openBelow reads the open children of a task, their open children and so on, deepest first, each
// with its key. What is below a closed task is not read: a closed child does not hold its parent.
func (c *Core) openBelow(ctx context.Context, root uuid.UUID) ([]*domain.Task, error) {
	prefix, err := c.keyPrefix(ctx)
	if err != nil {
		return nil, err
	}
	var out []*domain.Task
	for parents := []uuid.UUID{root}; len(parents) > 0; {
		var level []*domain.Task
		var next []uuid.UUID
		for _, id := range parents {
			children, err := c.childrenOf(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, ch := range children {
				if ch.DeletedAt == nil && ch.Status.Open() {
					ch.Key = domain.TaskKey(prefix, ch.Number)
					level, next = append(level, &ch), append(next, ch.ID)
				}
			}
		}
		out, parents = append(level, out...), next
	}
	return out, nil
}

// openChildrenNamed is the most tasks a refusal about children names (05#13).
const openChildrenNamed = 20

// noneHeld refuses a cascade over a held task, whoever holds it: force takes only the task the call
// names from its holder, never one below it (decision ERG-2372).
func noneHeld(below []*domain.Task) error {
	var held []string
	for _, t := range below {
		if t.CurrentAttemptID != nil && len(held) < openChildrenNamed {
			held = append(held, t.Key)
		}
	}
	if len(held) == 0 {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeTaskHeld, Detail: "open children are held, and cascade takes none from its holder, with force or without; release or drop them first (PC-4): " + strings.Join(held, ", ")}
}

// childrenClosed is PC-4 without cascade: a parent with an open child is not dropped or closed.
func (c *Core) childrenClosed(ctx context.Context, parent uuid.UUID) error {
	q := TaskListQuery{Query: domain.TaskQuery{Filter: domain.TaskFilter{Parent: &parent}, Sort: domain.TaskSort{Key: domain.SortOrder}}, Limit: openChildrenNamed}
	open, err := c.ports.Tasks.ListTasks(ctx, q)
	if err != nil || len(open) == 0 {
		return err
	}
	prefix, err := c.keyPrefix(ctx)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(open))
	for _, t := range open {
		keys = append(keys, domain.TaskKey(prefix, t.Number))
	}
	return &domain.RefusalError{Code: domain.CodeOpenChildren, Detail: "the task has open children; drop or close them first (PC-4): " + strings.Join(keys, ", ")}
}

// link makes the link of a drop as duplicate or superseded (02#7) under the graph lock, as link.add
// does, and returns the event about it; none when the resolution names no other task or the link is
// there already (decision W2-36c). The other task is not one that the call drops too.
func (r dropRun) link(ctx context.Context, d *Dropped) (*domain.Event, error) {
	c, in := r.c, r.in
	if in.Drop.OtherTask == nil {
		return nil, nil //nolint:nilnil // no other task: no link, which is not an error
	}
	other, err := c.task(ctx, *in.Drop.OtherTask)
	if err == nil {
		err = domain.CheckDropOther(d.ID, other.ID)
	}
	if err == nil && slices.ContainsFunc(d.Cascaded, func(t *domain.Task) bool { return t.ID == other.ID }) {
		err = domain.DropOtherCascaded()
	}
	if err != nil {
		return nil, err
	}
	l, _ := domain.DropLink(in.Drop.Resolution, d.ID, other.ID)
	switch _, err = c.ports.Links.FindLink(ctx, l.From, l.To, l.Kind); {
	case err == nil:
		return nil, nil //nolint:nilnil // the link is there already: nothing to write (W2-36c)
	case !errors.Is(err, ErrNotFound):
		return nil, err
	}
	l = domain.NewLink(domain.Link{ID: c.ports.IDs.New(), From: l.From, To: l.To, Kind: l.Kind, CreatedBy: r.caller.ActorID, CreatedAt: r.now})
	if err = c.ports.Links.InsertLink(ctx, l); err != nil {
		return nil, err
	}
	return &domain.Event{Action: OpTaskDrop, Entity: domain.EntityLink, EntityID: l.ID, Changes: domain.LinkChanges(l, false), Reason: in.Reason}, nil
}
