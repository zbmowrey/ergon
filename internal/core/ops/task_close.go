package ops

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// task.close marks a task done by hand, without an attempt's result (T-23); task.reopen brings a
// done or dropped task back (T-24).
const (
	OpTaskClose  = domain.OpTaskClose
	OpTaskReopen = domain.OpTaskReopen
)

// TaskClose is what task.close takes: the task by id or key, the reason, which a close requires
// (E-4), and force, which takes a held task from its holder (F-1).
type TaskClose struct {
	Task   string  `json:"task"`
	Reason *string `json:"reason,omitempty"`
	Force  bool    `json:"force,omitempty"`
}

// TaskReopen is what task.reopen takes: the task, whether to go on to ready, and a reason, which
// is optional.
type TaskReopen struct {
	Task   string  `json:"task"`
	Ready  bool    `json:"ready,omitempty"`
	Reason *string `json:"reason,omitempty"`
}

// CloseTask moves a task from any open status but in_review to done, with resolution completed and
// no result attempt (T-23). A parent with an open child is refused with open_children (PC-4).
func (c *Core) CloseTask(ctx context.Context, caller domain.Caller, in TaskClose) (domain.Task, error) {
	return transit(ctx, c, caller, mover[TaskClose]{
		op: OpTaskClose, in: in, task: in.Task, reason: in.Reason,
		validate: func(in TaskClose) error {
			if in.Reason == nil {
				return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the close is not valid", Fields: []domain.FieldProblem{
					{Field: argReason, Code: domain.FieldRequired, Problem: "is required: why the task is done without an attempt's result"},
				}}
			}
			return domain.CheckReason(in.Reason)
		},
		move: func(_ context.Context, _ *domain.Task) (domain.Move, error) {
			return domain.Move{Op: OpTaskClose, Note: in.Reason}, nil
		},
		check: c.childrenClosed, takes: true, force: in.Force, graph: true,
		after: func(ctx context.Context, t *domain.Task, now time.Time) ([]effect, error) {
			withdrawn, err := c.withdrawBlocking(ctx, OpTaskClose, t.ID, in.Reason, now) // Q-7
			return eventEffects(t, withdrawn...), err
		},
	})
}

// ReopenTask moves a done or dropped task to inbox, or to ready when the call asks and the ready
// rule holds (T-24). It clears resolution, closed_at and result_attempt_id; attempts and history stay.
func (c *Core) ReopenTask(ctx context.Context, caller domain.Caller, in TaskReopen) (domain.Task, error) {
	return transit(ctx, c, caller, mover[TaskReopen]{
		op: OpTaskReopen, in: in, task: in.Task, reason: in.Reason,
		validate: func(in TaskReopen) error { return domain.CheckReason(in.Reason) },
		move: func(ctx context.Context, t *domain.Task) (domain.Move, error) {
			m := domain.Move{Op: OpTaskReopen, Note: in.Reason, Ready: in.Ready, Reapprove: c.ports.PasskeyRequired}
			if t.Status.Open() {
				return m, nil // the table refuses it
			}
			err := c.underOpen(ctx, t, domain.StatusInbox)
			if err == nil && in.Ready {
				m.Facts, err = c.readyFacts(ctx, t)
			}
			return m, err
		},
		apply: func(t *domain.Task, _ time.Time) {
			if c.ports.PasskeyRequired {
				t.ApprovedAt, t.ApprovedBy = nil, nil // one approval, one run (02#11.1, PK-5)
			}
		},
		graph: true,
	})
}

// mover is one write that moves a task by the transition table: its input, the move it asks for,
// and a check that runs once the table allows the move.
type mover[In any] struct {
	op       string
	in       In
	task     string
	reason   *string
	validate func(In) error
	move     func(context.Context, *domain.Task) (domain.Move, error)
	check    func(context.Context, uuid.UUID) error
	// apply sets what the move changes beside the status fields, such as an approval (AP-2).
	apply func(*domain.Task, time.Time)
	// after adds the effects that follow the task's own event, such as a comment (W4-07a).
	after func(ctx context.Context, t *domain.Task, now time.Time) ([]effect, error)
	// takes marks a move that may take a held task from its holder: with force, or by the holder
	// itself, it ends the open attempt as cancelled (F-1, W4-08).
	takes bool
	force bool
	graph bool // under the graph lock: a close or a reopen (PC-7)
}

// transit runs a mover: the task locked, the move decided by domain.Transit, one event with the
// status before and after, and the version up by one.
func transit[In any](ctx context.Context, c *Core, caller domain.Caller, mv mover[In]) (domain.Task, error) {
	out, err := write(ctx, c, caller, writeOp[In, *domain.Task]{
		op: mv.op, in: mv.in, validate: mv.validate,
		body: underGraph(c, func(In) bool { return mv.graph }, withAfter(mv.after, func(ctx context.Context, _ In, now time.Time) (*domain.Task, []effect, error) {
			before, err := c.taskForUpdate(ctx, mv.task)
			if err != nil {
				return nil, nil, err
			}
			m, err := moveOf(ctx, c, caller, mv, &before)
			var step domain.Step
			if err == nil {
				step, err = domain.Transit(&before, m)
			}
			if err == nil && mv.check != nil {
				err = mv.check(ctx, before.ID)
			}
			if err != nil {
				return nil, nil, err
			}
			t := before
			domain.ApplyStep(&t, step, now)
			if mv.apply != nil {
				mv.apply(&t, now)
			}
			e, err := c.finishMove(ctx, caller.ActorID, moveDone{op: mv.op, before: &before, after: &t, reason: mv.reason, takes: mv.takes}, now)
			if err != nil {
				return nil, nil, err
			}
			return &t, []effect{{event: e, task: &t}}, nil
		})),
	})
	if err != nil {
		return domain.Task{}, err
	}
	return *out, nil
}

// withAfter runs body, then after (when there is one) for the task body changed, adding its effects
// to the body's (W4-07a).
func withAfter[In any](
	after func(context.Context, *domain.Task, time.Time) ([]effect, error),
	body func(context.Context, In, time.Time) (*domain.Task, []effect, error),
) func(context.Context, In, time.Time) (*domain.Task, []effect, error) {
	if after == nil {
		return body
	}
	return func(ctx context.Context, in In, now time.Time) (*domain.Task, []effect, error) {
		t, effects, err := body(ctx, in, now)
		if err != nil {
			return nil, nil, err
		}
		more, err := after(ctx, t, now)
		return t, append(effects, more...), err
	}
}

// moveOf is the move mv asks for on t, with what F-1 reads when the move may take a held task.
func moveOf[In any](ctx context.Context, c *Core, caller domain.Caller, mv mover[In], t *domain.Task) (domain.Move, error) {
	m, err := mv.move(ctx, t)
	if err != nil || !mv.takes {
		return m, err
	}
	return m, c.forced(ctx, caller, t, &m, mv.force)
}

// eventEffects are events about t, in order, as effects; a nil event is none.
func eventEffects(t *domain.Task, events ...*domain.Event) []effect {
	out := make([]effect, 0, len(events))
	for _, e := range events {
		if e != nil {
			out = append(out, effect{event: e, task: t})
		}
	}
	return out
}

// readyFacts is what the ready rule needs beyond the task's row (13.2): whether its lane is
// archived, whether it has a child and how many blocking questions are open on it (item 3, W4-06).
func (c *Core) readyFacts(ctx context.Context, t *domain.Task) (domain.ReadyFacts, error) {
	var f domain.ReadyFacts
	if t.Lane != nil {
		lanes, err := c.ports.Lanes.Lanes(ctx)
		if err != nil {
			return f, err
		}
		i := slices.IndexFunc(lanes, func(l domain.Lane) bool { return l.Key == *t.Lane })
		f.LaneArchived = i >= 0 && lanes[i].ArchivedAt != nil
	}
	var err error
	if f.HasChildren, err = c.hasChild(ctx, t.ID, domain.DeletedExclude); err == nil {
		f.OpenBlockingQuestions, err = c.openBlocking(ctx, t.ID)
	}
	return f, err
}

// hasChild says whether task id is a parent by its children, open or closed (PC-1); deleted says
// whether a deleted one counts.
func (c *Core) hasChild(ctx context.Context, id uuid.UUID, deleted domain.Deleted) (bool, error) {
	children, err := c.ports.Tasks.ListTasks(ctx, TaskListQuery{Query: domain.TaskQuery{
		Filter: domain.TaskFilter{Parent: &id, IncludeClosed: true, Deleted: deleted}, Sort: domain.TaskSort{Key: domain.SortOrder},
	}, Limit: 1})
	return len(children) > 0, err
}
