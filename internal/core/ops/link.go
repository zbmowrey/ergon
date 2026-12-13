package ops

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The link operations (02#16.2): produce, on REST and MCP.
const (
	OpLinkAdd    = "link.add"
	OpLinkRemove = "link.remove"
)

// LinkAdd is what link.add takes: the two tasks, the kind, the note and the event's reason.
type LinkAdd struct {
	Link   domain.LinkInput `json:"link"`
	Reason *string          `json:"reason,omitempty"`
}

// LinkRemove is what link.remove takes: the link's id and the event's reason.
type LinkRemove struct {
	Link   string  `json:"link"`
	Reason *string `json:"reason,omitempty"`
}

// LinkAnswer is link.add's and link.remove's answer: the link and its two tasks; From carries the
// event's seq.
type LinkAnswer struct {
	Link domain.Link `json:"link"`
	From domain.Task `json:"from"`
	To   domain.Task `json:"to"`
}

// AddLink relates two tasks (02#7, P-14) under the instance's graph lock (01#7.3), so the checks of
// LK-1 and LK-2 see every link committed before, and two edits cannot together close a loop (I-13).
func (c *Core) AddLink(ctx context.Context, caller domain.Caller, in LinkAdd) (LinkAnswer, error) {
	out, err := write(ctx, c, caller, writeOp[LinkAdd, *LinkAnswer]{
		op: OpLinkAdd, in: in,
		validate: func(in LinkAdd) error {
			return errors.Join(domain.CheckLinkInput(in.Link), domain.CheckReason(in.Reason))
		},
		body: c.addLink(caller.ActorID),
	})
	if err != nil {
		return LinkAnswer{}, err
	}
	return *out, nil
}

func (c *Core) addLink(by uuid.UUID) func(context.Context, LinkAdd, time.Time) (*LinkAnswer, []effect, error) {
	return func(ctx context.Context, in LinkAdd, now time.Time) (*LinkAnswer, []effect, error) {
		from, to, err := c.linkEnds(ctx, in.Link.From, in.Link.To)
		if err != nil {
			return nil, nil, err
		}
		l := domain.NewLink(domain.Link{ID: c.ports.IDs.New(), From: from.ID, To: to.ID, Kind: in.Link.Kind, Note: in.Link.Note, CreatedBy: by, CreatedAt: now})
		if l.From != from.ID { // related_to keeps the smaller id first
			from, to = to, from
		}
		if err = c.ports.Links.LockGraph(ctx); err != nil {
			return nil, nil, err
		}
		if err = c.linkFree(ctx, l); err != nil {
			return nil, nil, err
		}
		if err = c.ports.Links.InsertLink(ctx, l); err != nil {
			return nil, nil, err
		}
		if from, err = c.touch(ctx, from.ID, now); err != nil {
			return nil, nil, err
		}
		out := &LinkAnswer{Link: l, From: from, To: to}
		e := &domain.Event{Action: OpLinkAdd, Entity: domain.EntityLink, EntityID: l.ID, Changes: domain.LinkChanges(l, false), Reason: in.Reason}
		return out, []effect{{event: e, task: &out.From}}, nil
	}
}

// linkEnds reads the two tasks a link names: each must exist (P-14 criterion 3), and they must
// differ (LK-1).
func (c *Core) linkEnds(ctx context.Context, fromRef, toRef string) (domain.Task, domain.Task, error) {
	from, err := c.task(ctx, fromRef)
	if err != nil {
		return domain.Task{}, domain.Task{}, err
	}
	to, err := c.task(ctx, toRef)
	if err != nil {
		return domain.Task{}, domain.Task{}, err
	}
	return from, to, domain.CheckLinkEnds(from.ID, to.ID)
}

// linkFree refuses a second link of one kind between the same tasks (LK-1) and a depends_on link
// that would close a loop (LK-2), naming the loop by keys.
func (c *Core) linkFree(ctx context.Context, l domain.Link) error {
	existing, err := c.ports.Links.FindLink(ctx, l.From, l.To, l.Kind)
	switch {
	case err == nil:
		return domain.DuplicateLinkRefusal(existing.ID)
	case !errors.Is(err, ErrNotFound):
		return err
	case l.Kind != domain.LinkDependsOn:
		return nil
	}
	loop, err := domain.DependencyPath(l.To, l.From, c.dependsOn(ctx))
	if err != nil || loop == nil {
		return err
	}
	keys := make([]string, 0, len(loop)+1)
	for _, id := range append([]uuid.UUID{l.From}, loop...) {
		t, err := c.task(ctx, id.String())
		if err != nil {
			return err
		}
		keys = append(keys, t.Key)
	}
	return domain.CycleRefusal(keys)
}

// dependsOn reads the tasks one task depends on, for the walk of domain.DependencyPath.
func (c *Core) dependsOn(ctx context.Context) func(uuid.UUID) ([]uuid.UUID, error) {
	return func(task uuid.UUID) ([]uuid.UUID, error) {
		links, err := c.ports.Links.DependsOn(ctx, task)
		out := make([]uuid.UUID, 0, len(links))
		for _, l := range links {
			out = append(out, l.To)
		}
		return out, err
	}
}

// touch moves the last activity of a link event's task (02#4.9), under its row lock; the version stays (CM-4).
func (c *Core) touch(ctx context.Context, task uuid.UUID, now time.Time) (domain.Task, error) {
	t, err := c.taskForUpdate(ctx, task.String())
	if err != nil {
		return domain.Task{}, err
	}
	t.LastActivityAt = now
	return t, c.ports.Tasks.UpdateTask(ctx, t)
}

// RemoveLink deletes a link (LK-4): both tasks lose it, and its event keeps what it was.
func (c *Core) RemoveLink(ctx context.Context, caller domain.Caller, in LinkRemove) (LinkAnswer, error) {
	out, err := write(ctx, c, caller, writeOp[LinkRemove, *LinkAnswer]{
		op: OpLinkRemove, in: in,
		validate: func(in LinkRemove) error { return domain.CheckReason(in.Reason) },
		body: func(ctx context.Context, in LinkRemove, now time.Time) (*LinkAnswer, []effect, error) {
			l, err := c.link(ctx, in.Link)
			if err != nil {
				return nil, nil, err
			}
			if err = c.ports.Links.DeleteLink(ctx, l.ID); err != nil {
				return nil, nil, err
			}
			from, to, err := c.linkEnds(ctx, l.From.String(), l.To.String())
			if err != nil {
				return nil, nil, err
			}
			if from, err = c.touch(ctx, from.ID, now); err != nil {
				return nil, nil, err
			}
			out := &LinkAnswer{Link: l, From: from, To: to}
			e := &domain.Event{Action: OpLinkRemove, Entity: domain.EntityLink, EntityID: l.ID, Changes: domain.LinkChanges(l, true), Reason: in.Reason}
			return out, []effect{{event: e, task: &out.From}}, nil
		},
	})
	if err != nil {
		return LinkAnswer{}, err
	}
	return *out, nil
}

// link reads the link ref names by its id; anything else is not_found.
func (c *Core) link(ctx context.Context, ref string) (domain.Link, error) {
	missing := &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityLink, Detail: "no link " + ref}
	id, err := uuid.Parse(ref)
	if err != nil {
		return domain.Link{}, missing
	}
	l, err := c.ports.Links.Link(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return domain.Link{}, missing
	}
	return l, err
}
