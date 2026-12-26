package ops

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskCreateBatch files up to 50 tasks in one call, all or none (P-05).
const OpTaskCreateBatch = "task.create_batch"

// TaskBatch is what task.create_batch takes: the items and the reason on every event (OP-7).
type TaskBatch struct {
	Items  []domain.BatchItem `json:"items"`
	Reason *string            `json:"reason,omitempty"`
}

// BatchCreated is one item of task.create_batch's answer: its local name and its task as stored.
type BatchCreated struct {
	LocalName string       `json:"local_name"`
	Task      *domain.Task `json:"task"`
}

// CreateTaskBatch files every item of a batch as task.create would, in one unit of work: the
// items whose parent is another item after that item, then each item's links, "@name" naming the
// item's new task (P-05 criterion 1). Any refusal files none and names the item and the field
// (criterion 2); a key replays the answer (criterion 3). The answer is in input order.
func (c *Core) CreateTaskBatch(ctx context.Context, caller domain.Caller, in TaskBatch) ([]BatchCreated, error) {
	return write(ctx, c, caller, writeOp[TaskBatch, []BatchCreated]{
		op: OpTaskCreateBatch, in: in,
		validate: func(in TaskBatch) error {
			return errors.Join(domain.CheckBatch(in.Items, domain.WriterProducer), domain.CheckReason(in.Reason))
		},
		body: underGraph(c, always, underOrder(c, always, c.createBatch(caller.ActorID))),
	})
}

// batchFiler files one batch inside its unit of work: the call's input and time, and the new
// tasks by input index and by local name.
type batchFiler struct {
	c     *Core
	by    uuid.UUID
	in    TaskBatch
	now   time.Time
	tasks []*domain.Task
	ids   map[string]uuid.UUID
}

func (c *Core) createBatch(by uuid.UUID) func(context.Context, TaskBatch, time.Time) ([]BatchCreated, []effect, error) {
	return func(ctx context.Context, in TaskBatch, now time.Time) ([]BatchCreated, []effect, error) {
		f := &batchFiler{c: c, by: by, in: in, now: now, tasks: make([]*domain.Task, len(in.Items)), ids: map[string]uuid.UUID{}}
		return f.file(ctx)
	}
}

// file files the items, parents first, then makes their links in input order.
func (f *batchFiler) file(ctx context.Context) ([]BatchCreated, []effect, error) {
	order, err := domain.BatchOrder(f.in.Items)
	if err != nil {
		return nil, nil, err
	}
	if err = f.lock(ctx); err != nil {
		return nil, nil, err
	}
	var effects []effect
	for _, i := range order {
		e, err := f.task(ctx, i)
		if err != nil {
			return nil, nil, err
		}
		effects = append(effects, e...)
	}
	for i := range f.in.Items {
		e, err := f.links(ctx, i)
		if err != nil {
			return nil, nil, err
		}
		effects = append(effects, e...)
	}
	out := make([]BatchCreated, len(f.in.Items))
	for i, it := range f.in.Items {
		out[i] = BatchCreated{LocalName: it.LocalName, Task: f.tasks[i]}
	}
	return out, effects, nil
}

// lock takes what the items share with other writes before the first is filed, in the one order of
// 01#7.3: the rows of the older tasks they name, then their tags. A name that is no task is left
// for its item to refuse.
func (f *batchFiler) lock(ctx context.Context) error {
	var tags []string
	for _, it := range f.in.Items {
		names, _ := it.Fields["tags"].([]string)
		tags = domain.TagTask(tags, names, true)
		for _, ref := range olderRefs(it) {
			if err := f.lockOlder(ctx, ref); err != nil {
				return err
			}
		}
	}
	return f.c.addTags(ctx, tags, f.now)
}

// olderRefs is the tasks an item names besides the batch's own.
func olderRefs(it domain.BatchItem) []string {
	refs := make([]string, 0, len(it.Links)+1)
	if it.Parent != nil {
		refs = append(refs, *it.Parent)
	}
	if id, ok := it.Fields[fieldParentID].(uuid.UUID); ok {
		refs = append(refs, id.String())
	}
	for _, l := range it.Links {
		refs = append(refs, l.To)
	}
	return slices.DeleteFunc(refs, func(ref string) bool { _, local := domain.LocalRef(ref); return local })
}

func (f *batchFiler) lockOlder(ctx context.Context, ref string) error {
	_, err := f.c.taskForUpdate(ctx, ref)
	if _, refused := domain.RefusalOf(err); refused {
		return nil
	}
	return err
}

// task files item i as task.create would, its parent "@name" being that item's new task.
func (f *batchFiler) task(ctx context.Context, i int) ([]effect, error) {
	it := f.in.Items[i]
	fields := maps.Clone(it.Fields)
	if it.Parent != nil {
		parent, err := f.ref(ctx, *it.Parent)
		if err != nil {
			return nil, inItem(err, i, it.LocalName, domain.BatchParent)
		}
		fields["parent_id"] = parent
	}
	t, e, err := f.c.createTask(f.by)(ctx, TaskInput{Fields: fields, Reason: f.in.Reason}, f.now)
	if err != nil {
		return nil, inItem(err, i, it.LocalName, "")
	}
	f.tasks[i], f.ids[it.LocalName] = t, t.ID
	return e, nil
}

// ref is the task ref names: "@name" is the item's new task, else a task's id or key.
func (f *batchFiler) ref(ctx context.Context, ref string) (uuid.UUID, error) {
	if name, local := domain.LocalRef(ref); local {
		return f.ids[name], nil // CheckBatch made sure the item is there; BatchOrder filed it first
	}
	t, err := f.c.task(ctx, ref)
	return t.ID, err
}

// links makes item i's links, each named in a refusal by its place.
func (f *batchFiler) links(ctx context.Context, i int) ([]effect, error) {
	it := f.in.Items[i]
	effects := make([]effect, 0, len(it.Links))
	for j, l := range it.Links {
		e, err := f.link(ctx, f.tasks[i], l)
		if err != nil {
			return nil, inItem(err, i, it.LocalName, fmt.Sprintf("%s/%d/to", domain.BatchLinks, j))
		}
		effects = append(effects, e)
	}
	return effects, nil
}

// link makes one link from a new task as link.add would, under the graph lock (LK-1, LK-2); its
// event is about the link's from task.
func (f *batchFiler) link(ctx context.Context, from *domain.Task, l domain.BatchLink) (effect, error) {
	to, err := f.ref(ctx, l.To)
	if err != nil {
		return effect{}, err
	}
	if err = domain.CheckLinkEnds(from.ID, to); err != nil {
		return effect{}, err
	}
	link := domain.NewLink(domain.Link{ID: f.c.ports.IDs.New(), From: from.ID, To: to, Kind: l.Kind, Note: l.Note, CreatedBy: f.by, CreatedAt: f.now})
	if err = f.c.linkFree(ctx, link); err != nil {
		return effect{}, err
	}
	if err = f.c.ports.Links.InsertLink(ctx, link); err != nil {
		return effect{}, err
	}
	about, err := f.about(ctx, link.From)
	if err != nil {
		return effect{}, err
	}
	e := &domain.Event{Action: OpLinkAdd, Entity: domain.EntityLink, EntityID: link.ID, Changes: domain.LinkChanges(link, false), Reason: f.in.Reason}
	return effect{event: e, task: about}, nil
}

// about is the task a link event is about, its from end (related_to keeps the smaller id first,
// so it may be an older task than the item's): a task of the batch, or an older one touched (02#4.9).
func (f *batchFiler) about(ctx context.Context, from uuid.UUID) (*domain.Task, error) {
	for _, t := range f.tasks {
		if t != nil && t.ID == from {
			return t, nil
		}
	}
	older, err := f.c.touch(ctx, from, f.now)
	return &older, err
}

// inItem names item i (by index and local name) in a refusal from filing it: each field becomes
// items/i/field, and a refusal with no field names member, or the item when member is "".
func inItem(err error, i int, name, member string) error {
	r, ok := domain.RefusalOf(err)
	if !ok {
		return err
	}
	out := *r
	out.Detail = fmt.Sprintf("item %q (%s): %s; nothing was filed", name, domain.ItemField(i, ""), r.Detail)
	out.Fields = make([]domain.FieldProblem, 0, max(1, len(r.Fields)))
	for _, f := range r.Fields {
		if member != "" {
			f.Field = member
		}
		f.Field = domain.ItemField(i, f.Field)
		out.Fields = append(out.Fields, f)
	}
	if len(out.Fields) == 0 {
		code := domain.FieldNotAllowed
		if r.Code == domain.CodeNotFound {
			code = domain.FieldNoSuchRow
		}
		out.Fields = append(out.Fields, domain.FieldProblem{Field: domain.ItemField(i, member), Code: code, Problem: r.Detail})
	}
	return &out
}
