package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TaskInput is what task.create takes: the task's fields by name and the reason stored on the
// event (OP-7), and inherit, the groups of the parent's fields to copy (PC-6). ready, links and
// attachments come with the tasks that build them.
type TaskInput struct {
	Fields  domain.Input `json:"fields"`
	Inherit []string     `json:"inherit,omitempty"`
	Reason  *string      `json:"reason,omitempty"`
}

// CreateTask files one task (T-01) and returns it as stored, with its key, version 1 and the
// seq of its one event (OP-9).
func (c *Core) CreateTask(ctx context.Context, caller domain.Caller, in TaskInput) (domain.Task, error) {
	t, err := write(ctx, c, caller, writeOp[TaskInput, *domain.Task]{
		op: OpTaskCreate, in: in, validate: checkTaskInput,
		body: underGraph(c, func(in TaskInput) bool { return namesParent(in.Fields) }, c.createTask(caller.ActorID)),
	})
	if err != nil {
		return domain.Task{}, err
	}
	return *t, nil
}

func checkTaskInput(in TaskInput) error {
	if err := domain.CheckNewTask(in.Fields, domain.WriterProducer); err != nil {
		return err
	}
	if err := checkInherit(in); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

func (c *Core) createTask(by uuid.UUID) func(context.Context, TaskInput, time.Time) (*domain.Task, []effect, error) {
	return func(ctx context.Context, in TaskInput, now time.Time) (*domain.Task, []effect, error) {
		number, err := c.ports.Tasks.NextTaskNumber(ctx)
		if err != nil {
			return nil, nil, err
		}
		fields, err := c.childFields(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		t, err := domain.NewTask(domain.Filing{ID: c.ports.IDs.New(), Number: number, By: by}, fields, domain.WriterProducer, now)
		if err != nil {
			return nil, nil, err
		}
		if err = c.fileable(ctx, t, now); err != nil {
			return nil, nil, err
		}
		if t.Ordinal, err = c.bandEnd(ctx, t.Priority); err != nil {
			return nil, nil, err
		}
		if t.Key, err = c.taskKey(ctx, t.Number); err != nil {
			return nil, nil, err
		}
		if err := c.ports.Tasks.InsertTask(ctx, t); err != nil {
			return nil, nil, err
		}
		status := t.Status
		e := &domain.Event{
			Action: OpTaskCreate, Entity: domain.EntityTask, EntityID: t.ID,
			Changes: domain.TaskChanges(nil, &t), ToStatus: &status, Reason: in.Reason,
		}
		return &t, []effect{{event: e, task: &t}}, nil
	}
}

// childFields is a new task's fields: as given, and for a child the groups of its parent's fields
// inherit asks for (PC-6), once the parent is found able to take a child (PC-1, PC-3, PC-7).
func (c *Core) childFields(ctx context.Context, in TaskInput) (domain.Input, error) {
	id, ok := in.Fields[fieldParentID].(uuid.UUID)
	if !ok {
		return in.Fields, nil
	}
	parent, err := c.parentOf(ctx, id, domain.StatusInbox)
	if err == nil {
		err = c.placeUnder(ctx, uuid.Nil, parent, 0)
	}
	if err != nil {
		return nil, err
	}
	return inherit(in.Fields, &parent, in.Inherit), nil
}

// taskInvalid is the detail of a validation_failed that names the task's fields.
const taskInvalid = "the task is not valid"

// bandEnd is the ordinal at the end of band p, under the order's lock (OR-1, OR-3): one past
// the band's last, so a task filed or moved there by another write in the meantime never shares it.
func (c *Core) bandEnd(ctx context.Context, p domain.Priority) (string, error) {
	if err := c.ports.Tasks.LockOrder(ctx); err != nil {
		return "", err
	}
	last, err := c.ports.Tasks.LastOrdinal(ctx, p)
	return domain.OrdinalAfter(last), err
}

// fileable checks and writes what a new task needs besides its own row: its external_ref is
// free, its lane takes tasks, and its tags exist.
func (c *Core) fileable(ctx context.Context, t domain.Task, now time.Time) error {
	if err := c.refFree(ctx, t.ExternalRef); err != nil {
		return err
	}
	if _, err := c.routable(ctx, t.Lane); err != nil {
		return err
	}
	if err := c.knownAgentKind(ctx, t.AgentKind); err != nil {
		return err
	}
	return c.addTags(ctx, t.Tags, now)
}

// refFree refuses an external_ref another task holds (duplicate, naming it).
func (c *Core) refFree(ctx context.Context, ref *string) error {
	if ref == nil {
		return nil
	}
	other, err := c.ports.Tasks.TaskIDByExternalRef(ctx, *ref)
	switch {
	case err == nil:
		return &domain.RefusalError{
			Code: domain.CodeDuplicate, Detail: "external_ref is already on task " + other.String(),
			Fields: []domain.FieldProblem{{Field: fieldExternalRef, Code: domain.FieldTaken, Problem: "is already on task " + other.String()}},
		}
	case errors.Is(err, ErrNotFound):
		return nil
	}
	return err
}

// routable refuses a lane that is not there or is archived: an archived lane takes no new tasks
// (S-32 criterion 2). A task with no lane is filed to none (the ready rule asks for one, 13.2).
// The refusal lists the lanes that take tasks (P-16 criterion 2). It answers the lane found.
func (c *Core) routable(ctx context.Context, key *string) (domain.Lane, error) {
	if key == nil {
		return domain.Lane{}, nil
	}
	lanes, err := c.ports.Lanes.Lanes(ctx)
	if err != nil {
		return domain.Lane{}, err
	}
	problem, open := "names no lane", make([]string, 0, len(lanes))
	for _, l := range lanes {
		switch {
		case l.Key == *key && l.ArchivedAt == nil:
			return l, nil
		case l.Key == *key:
			problem = "names an archived lane, which takes no new tasks"
		case l.ArchivedAt == nil:
			open = append(open, l.Key)
		}
	}
	return domain.Lane{}, &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: taskInvalid,
		Fields: []domain.FieldProblem{{Field: "lane", Code: domain.FieldNoSuchRow, Problem: problem + ": one of " + strings.Join(open, ", ")}},
	}
}

// knownAgentKind refuses an agent_kind no enabled actor has (W2-34a): only an actor of that kind
// may claim the task (02#4.6), so a kind nobody has would never be claimed. The refusal lists the
// kinds there are (P-16 criterion 2).
func (c *Core) knownAgentKind(ctx context.Context, kind *string) error {
	if kind == nil {
		return nil
	}
	actors, err := c.ports.Actors.Actors(ctx)
	if err != nil {
		return err
	}
	var kinds []string
	for _, a := range actors {
		if a.AgentKind != nil && a.DisabledAt == nil && !slices.Contains(kinds, *a.AgentKind) {
			kinds = append(kinds, *a.AgentKind)
		}
	}
	if slices.Contains(kinds, *kind) {
		return nil
	}
	slices.Sort(kinds)
	problem := "is no agent's kind: one of " + strings.Join(kinds, ", ")
	if len(kinds) == 0 {
		problem = "is no agent's kind: no enabled agent has a kind yet"
	}
	return &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: taskInvalid,
		Fields: []domain.FieldProblem{{Field: "agent_kind", Code: domain.FieldNotAllowed, Problem: problem}},
	}
}

// addTags creates the tags no task has used yet (02#6: a tag is created by its first use).
func (c *Core) addTags(ctx context.Context, names []string, now time.Time) error {
	if len(names) == 0 {
		return nil
	}
	tags := make([]domain.Tag, 0, len(names))
	for _, n := range names {
		tags = append(tags, domain.Tag{ID: c.ports.IDs.New(), Name: n, CreatedAt: now})
	}
	return c.ports.Tags.AddTags(ctx, tags)
}

// GetTask reads one task by its id or its key (OP-2). A deleted task is still returned
// (DL-2). Derived values and the lists on request come with the tasks that build them.
func (c *Core) GetTask(ctx context.Context, caller domain.Caller, ref string) (domain.Task, error) {
	return read(ctx, c, caller, OpTaskGet, func(ctx context.Context) (domain.Task, error) {
		return c.task(ctx, ref)
	})
}

// The lists task.get's include adds (04#7.4) that exist so far; IncludeMax caps each (04#7.4: the
// rest is for the list route).
const (
	IncludeAttachments = "attachments"
	IncludeComments    = "comments"
	IncludeQuestions   = "questions"
	IncludeLinks       = "links"
	IncludeMax         = 50
)

// TaskWith is task.get's answer: the task and, for each list asked for, its first IncludeMax rows
// (nil for a list not asked for). Links are the task's from either end, each with both its tasks.
// Children are a parent's derived counts (nil for a task that is no parent); ChildList is
// include=children's list. Comments are the oldest ones, and MoreComments says some were left out.
// Operations are those the caller may call on the task now (available_operations).
type TaskWith struct {
	Task        domain.Task
	Attachments []domain.Attachment
	Links       []LinkAnswer
	Children    *ChildCounts
	ChildList   []domain.Task
	Questions   []QuestionView
	Flags       domain.FlagSet
	Operations  []string

	Comments     []domain.Comment
	MoreComments bool
}

// GetTaskWith is GetTask with the lists named in include (04#7.4).
func (c *Core) GetTaskWith(ctx context.Context, caller domain.Caller, ref string, include []string) (TaskWith, error) {
	return read(ctx, c, caller, OpTaskGet, func(ctx context.Context) (TaskWith, error) {
		t, err := c.taskOrClosest(ctx, ref)
		out := TaskWith{Task: t}
		if err == nil {
			err = c.withDerived(ctx, caller, &out)
		}
		if err == nil {
			err = c.withComments(ctx, &out, include)
		}
		if err == nil && slices.Contains(include, IncludeAttachments) {
			out.Attachments, err = c.ports.Attachments.ListAttachments(ctx, AttachmentQuery{Task: t.ID, Limit: IncludeMax}) // removed ones hidden (02#9)
		}
		if err == nil && slices.Contains(include, IncludeLinks) {
			out.Links, err = c.taskLinks(ctx, t)
		}
		if err == nil {
			err = c.withChildren(ctx, &out, include)
		}
		if err == nil && slices.Contains(include, IncludeQuestions) {
			out.Questions, err = c.taskQuestions(ctx, &out.Task)
			out.Questions = out.Questions[:min(len(out.Questions), IncludeMax)]
		}
		return out, err
	})
}

// withDerived adds the task's flags at the clock and the operations open to the caller (02#15).
func (c *Core) withDerived(ctx context.Context, caller domain.Caller, out *TaskWith) error {
	var err error
	if out.Flags, err = c.flagOf(ctx, out.Task); err == nil {
		out.Operations, err = c.taskOperations(ctx, caller, &out.Task)
	}
	return err
}

// withComments adds, with include=comments, the task's first IncludeMax comments, oldest first,
// and whether more follow.
func (c *Core) withComments(ctx context.Context, out *TaskWith, include []string) error {
	if !slices.Contains(include, IncludeComments) {
		return nil
	}
	rows, err := c.ports.Comments.TaskComments(ctx, CommentQuery{Task: out.Task.ID, Limit: IncludeMax + 1})
	if err != nil {
		return err
	}
	out.Comments, out.MoreComments = append([]domain.Comment{}, rows[:min(len(rows), IncludeMax)]...), len(rows) > IncludeMax
	return nil
}

// taskLinks reads a task's first IncludeMax links from either end, each with its other task.
func (c *Core) taskLinks(ctx context.Context, t domain.Task) ([]LinkAnswer, error) {
	all, err := c.ports.Links.TaskLinks(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	out := make([]LinkAnswer, 0, min(len(all), IncludeMax))
	for _, l := range all[:min(len(all), IncludeMax)] {
		inverse := l.To == t.ID // seen from the to end: the other task is the from one (02#7)
		otherID := map[bool]uuid.UUID{false: l.To, true: l.From}[inverse]
		other, err := c.task(ctx, otherID.String())
		if err != nil {
			return nil, err
		}
		a := LinkAnswer{Link: l, From: t, To: other}
		if inverse {
			a.From, a.To = other, t
		}
		out = append(out, a)
	}
	return out, nil
}

// TaskHistory reads a page of one task's events in seq order: those after page.After.
func (c *Core) TaskHistory(ctx context.Context, caller domain.Caller, ref string, page Page) (EventPage, error) {
	return read(ctx, c, caller, OpTaskHistory, func(ctx context.Context) (EventPage, error) {
		limit, err := page.check()
		if err != nil {
			return EventPage{}, err
		}
		t, err := c.task(ctx, ref)
		if err != nil {
			return EventPage{}, err
		}
		return c.events(ctx, EventQuery{After: page.After, TaskID: &t.ID}, limit)
	})
}

// CountTasks counts the tasks not deleted: the live page's one live prop (PH-04) and the ticks'
// working query, until flow.summary (phase 5) and lease.sweep take their places.
func (c *Core) CountTasks(ctx context.Context, caller domain.Caller) (int, error) {
	return read(ctx, c, caller, OpTaskCount, c.ports.Tasks.CountTasks)
}

// CountTasksByStatus counts the tasks not deleted in each status: the frame's counts (07#2,
// W5-01). It is task.count's question asked per status, so it needs no operation of its own (FT);
// every status is present, 0 when it has none.
func (c *Core) CountTasksByStatus(ctx context.Context, caller domain.Caller) (map[domain.Status]int, error) {
	return read(ctx, c, caller, OpTaskCount, func(ctx context.Context) (map[domain.Status]int, error) {
		counts, err := c.ports.Tasks.CountTasksByStatus(ctx)
		if err != nil {
			return nil, err
		}
		open, _ := domain.StatusesOf(domain.GroupOpen)
		closed, _ := domain.StatusesOf(domain.GroupClosed)
		out := make(map[domain.Status]int, len(open)+len(closed))
		for _, s := range append(open, closed...) {
			out[s] = counts[s]
		}
		return out, nil
	})
}

// task reads the task ref names, with its key.
func (c *Core) task(ctx context.Context, ref string) (domain.Task, error) {
	id, err := uuid.Parse(ref)
	if err != nil {
		if id, err = c.taskIDByKey(ctx, ref); err != nil {
			return domain.Task{}, err
		}
	}
	t, err := c.ports.Tasks.Task(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return domain.Task{}, noTask(ref)
	}
	if err != nil {
		return domain.Task{}, err
	}
	t.Key, err = c.taskKey(ctx, t.Number)
	return t, err
}

func (c *Core) taskIDByKey(ctx context.Context, key string) (uuid.UUID, error) {
	prefix, err := c.keyPrefix(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	n, ok := domain.TaskNumberOf(prefix, key)
	if !ok {
		return uuid.Nil, noTask(key)
	}
	id, err := c.ports.Tasks.TaskIDByNumber(ctx, n)
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, noTask(key)
	}
	return id, err
}

func noTask(ref string) error {
	return &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityTask, Detail: fmt.Sprintf("no task %q", ref)}
}

// taskKey is the key of task number n under the prefix setting (02#4.1).
func (c *Core) taskKey(ctx context.Context, n int64) (string, error) {
	prefix, err := c.keyPrefix(ctx)
	return domain.TaskKey(prefix, n), err
}

func (c *Core) keyPrefix(ctx context.Context) (string, error) {
	raw, err := c.ports.Settings.Setting(ctx, domain.SettingKeyPrefix)
	if errors.Is(err, ErrNotFound) {
		return domain.DefaultKeyPrefix, nil
	}
	if err != nil {
		return "", err
	}
	var prefix string
	if err := json.Unmarshal(raw, &prefix); err != nil {
		return "", fmt.Errorf("ops: setting %s is not a string: %w", domain.SettingKeyPrefix, err)
	}
	return prefix, nil
}
