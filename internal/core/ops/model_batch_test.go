package ops_test

import (
	"context"
	"fmt"
	"slices"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.create_batch (TS-2, W3-07): one to three items, now and then one not valid,
// a later item's parent or depends_on link naming an earlier one as @name. An accepted batch
// writes one task.create event per item, then one link.add event per link, all in one call; a
// refused one writes nothing at all (P-05 criteria 1 and 2).
func (m *model) createBatch(rt *rapid.T) {
	c := caller(rt)
	in := batchInput(rt)
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" {
		code = codeOf(domain.CheckBatch(in.Items, domain.WriterProducer))
	}
	before := m.written()
	got, err := m.h.CreateTaskBatch(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "task.create_batch", err, code)
		m.nothingWritten(rt, before, "a refused task.create_batch")
		return
	}
	if err != nil || len(got) != len(in.Items) {
		rt.Fatalf("task.create_batch of %+v answered %+v (error %v)", in.Items, got, err)
	}
	m.batchAnswered(rt, before, in, got)
	m.batchFiled(got, in)
}

// batchAnswered holds an accepted batch to its writes and its answer: each item's task in inbox at
// version 1, its parent the item it named.
func (m *model) batchAnswered(rt *rapid.T, before written, in ops.TaskBatch, got []ops.BatchCreated) {
	links := 0
	for _, it := range in.Items {
		links += len(it.Links)
	}
	if after := m.written(); after.events != before.events+int64(len(got)+links) || after.tasks != before.tasks+int64(len(got)) {
		rt.Fatalf("task.create_batch wrote %d events and %d tasks; want %d and %d", after.events-before.events, after.tasks-before.tasks, len(got)+links, len(got))
	}
	ids := map[string]domain.Task{}
	for i, b := range got {
		if b.LocalName != in.Items[i].LocalName || b.Task.Status != domain.StatusInbox || b.Task.Version != 1 {
			rt.Fatalf("task.create_batch answered item %d as %+v", i, b)
		}
		ids[b.LocalName] = *b.Task
	}
	for i, it := range in.Items {
		if it.Parent != nil {
			name, _ := domain.LocalRef(*it.Parent)
			if p := got[i].Task.ParentID; p == nil || *p != ids[name].ID {
				rt.Fatalf("item %s has parent %v; want %s", it.LocalName, p, ids[name].Key)
			}
		}
	}
}

// batchFiled records an accepted batch in the model, its events in the order the core writes them.
func (m *model) batchFiled(got []ops.BatchCreated, in ops.TaskBatch) {
	for _, i := range mustOrder(in.Items) {
		t := *got[i].Task
		m.tasks = append(m.tasks, t)
		m.events = append(m.events, modelEvent{task: t.ID, action: ops.OpTaskCreate, entity: domain.EntityTask})
	}
	for i, it := range in.Items {
		for _, l := range it.Links {
			name, _ := domain.LocalRef(l.To)
			from := got[i].Task.ID
			to := got[slices.IndexFunc(got, func(b ops.BatchCreated) bool { return b.LocalName == name })].Task.ID
			want := domain.NewLink(domain.Link{From: from, To: to, Kind: l.Kind})
			stored, _ := m.h.Store.FindLink(context.Background(), want.From, want.To, want.Kind)
			m.links = append(m.links, stored)
			m.events = append(m.events, modelEvent{task: from, action: ops.OpLinkAdd, entity: domain.EntityLink})
		}
	}
}

func mustOrder(items []domain.BatchItem) []int {
	order, err := domain.BatchOrder(items)
	if err != nil {
		panic(err)
	}
	return order
}

// batchInput draws one to three items: titles good and bad, now and then a duplicate local name,
// and items after the first naming the first as parent or as what they depend on.
func batchInput(rt *rapid.T) ops.TaskBatch {
	n := rapid.IntRange(1, 3).Draw(rt, "items")
	in := ops.TaskBatch{Items: make([]domain.BatchItem, 0, n)}
	for i := range n {
		it := domain.BatchItem{LocalName: fmt.Sprintf("t%d", i), Fields: domain.Input{}}
		it.Fields["title"] = rapid.SampledFrom([]string{"plan", "build", "ship", "plan", " "}).Draw(rt, "title")
		if sometimes(rt, 12, "a local name used twice") {
			it.LocalName = "t0"
		}
		if i > 0 && sometimes(rt, 3, "a parent in the batch") {
			it.Parent = new("@t0")
		}
		if i > 0 && sometimes(rt, 3, "a link in the batch") {
			it.Links = []domain.BatchLink{{Kind: domain.LinkDependsOn, To: "@t0"}}
		}
		in.Items = append(in.Items, it)
	}
	return in
}
