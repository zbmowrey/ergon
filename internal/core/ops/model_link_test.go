package ops_test

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's link.add and link.remove (TS-2, W2-33): refusals as expected; an accepted call touches its from task.

var linkKinds = []string{"depends_on", "depends_on", "duplicate_of", "supersedes", "follow_up_of", "related_to", "blocks"}

func (m *model) linkAdd(rt *rapid.T) {
	c := caller(rt)
	refs := []string{"ERG-404"}
	for _, t := range m.tasks[:min(3, len(m.tasks))] { // few tasks, so loops close often
		refs = append(refs, t.Key)
	}
	in := ops.LinkAdd{Link: domain.LinkInput{
		From: rapid.SampledFrom(refs).Draw(rt, "from"), To: rapid.SampledFrom(refs).Draw(rt, "to"),
		Kind: rapid.SampledFrom(linkKinds).Draw(rt, "kind"),
		Note: rapid.SampledFrom([]*string{nil, new("why"), new("a\nb")}).Draw(rt, "note"),
	}}
	code := m.expectLink(rt, c, in.Link)
	before := m.written()
	got, err := m.h.AddLink(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "link.add", err, code)
		m.nothingWritten(rt, before, "a refused link.add")
		return
	}
	if err != nil || got.Link.Kind != in.Link.Kind || got.Link.CreatedBy != c.ActorID {
		rt.Fatalf("link.add of %+v answered %+v (error %v)", in.Link, got.Link, err)
	}
	m.linked(rt, before, got, ops.OpLinkAdd)
	m.links = append(m.links, got.Link)
}

// expectLink is the code the model expects link.add to refuse in with, or "" when it is accepted.
func (m *model) expectLink(rt *rapid.T, c domain.Caller, in domain.LinkInput) domain.Code {
	if code := m.admits(rt, c, domain.CapProduce); code != "" {
		return code
	}
	if code := codeOf(domain.CheckLinkInput(in)); code != "" {
		return code
	}
	from, to := m.taskKeyed(in.From), m.taskKeyed(in.To)
	switch {
	case from == nil || to == nil:
		return domain.CodeNotFound
	case from.ID == to.ID:
		return domain.CodeValidationFailed
	}
	l := domain.NewLink(domain.Link{From: from.ID, To: to.ID, Kind: in.Kind})
	switch {
	case slices.ContainsFunc(m.links, func(k domain.Link) bool { return k.From == l.From && k.To == l.To && k.Kind == l.Kind }):
		return domain.CodeDuplicate
	case l.Kind == domain.LinkDependsOn && m.reaches(l.To, l.From):
		return domain.CodeCycle
	}
	return ""
}

func (m *model) linkRemove(rt *rapid.T) {
	c := caller(rt)
	ref := uuid.NewString()
	i := -1
	if len(m.links) > 0 && !sometimes(rt, 6, "an unknown link") {
		i = rapid.IntRange(0, len(m.links)-1).Draw(rt, "link")
		ref = m.links[i].ID.String()
	}
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" && i < 0 {
		code = domain.CodeNotFound
	}
	before := m.written()
	got, err := m.h.RemoveLink(context.Background(), c, ops.LinkRemove{Link: ref})
	if code != "" {
		refusedWith(rt, "link.remove", err, code)
		m.nothingWritten(rt, before, "a refused link.remove")
		return
	}
	if err != nil || got.Link != m.links[i] {
		rt.Fatalf("link.remove of %+v answered %+v (error %v)", m.links[i], got.Link, err)
	}
	m.linked(rt, before, got, ops.OpLinkRemove)
	m.links = slices.Delete(m.links, i, i+1)
}

// linked holds an accepted link call to one event about the link, its from task touched and at
// the same version, and the model takes the task as answered.
func (m *model) linked(rt *rapid.T, before written, got ops.LinkAnswer, action string) {
	after := m.written()
	if after.events != before.events+1 || after.signals != before.signals+1 || after.tasks != before.tasks {
		rt.Fatalf("%s wrote %d events and %d signals; want one of each", action, after.events-before.events, after.signals-before.signals)
	}
	i := slices.IndexFunc(m.tasks, func(t domain.Task) bool { return t.ID == got.Link.From })
	if t := got.From; i < 0 || t.Version != m.tasks[i].Version || t.LastEventSeq != after.events || !t.LastActivityAt.Equal(m.h.Clock.Now()) {
		rt.Fatalf("%s answered the from task %+v", action, got.From)
	}
	m.tasks[i] = got.From
	m.events = append(m.events, modelEvent{task: got.From.ID, action: action, entity: domain.EntityLink})
}

// reaches reports whether a chain of the model's depends_on links leads from one task to another
// (they never loop, so the walk ends).
func (m *model) reaches(from, to uuid.UUID) bool {
	return from == to || slices.ContainsFunc(m.links, func(l domain.Link) bool {
		return l.Kind == domain.LinkDependsOn && l.From == from && m.reaches(l.To, to)
	})
}

func (m *model) taskKeyed(key string) *domain.Task {
	if i := slices.IndexFunc(m.tasks, func(t domain.Task) bool { return t.Key == key }); i >= 0 {
		return &m.tasks[i]
	}
	return nil
}
