package ops_test

import (
	"context"
	"reflect"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's attachment.update (TS-2, W3-05): the actor who added an attachment, or an admin,
// changes its title, description or role; a change to nothing writes no event (02#9).
func (m *model) attachmentUpdate(rt *rapid.T) {
	c := caller(rt)
	in := ops.AttachmentUpdate{Attachment: "nope", Edit: domain.AttachmentEdit{Set: map[string]*string{}}}
	for _, name := range []string{"title", "description", "role", "url"} {
		if sometimes(rt, 3, name) {
			in.Edit.Set[name] = rapid.SampledFrom([]*string{nil, new("A"), new("evidence"), new("a\nb")}).Draw(rt, name+" value")
		}
	}
	j := -1
	if len(m.attachments) > 0 && !sometimes(rt, 6, "an unknown attachment") {
		j = rapid.IntRange(0, len(m.attachments)-1).Draw(rt, "attachment")
		in.Attachment = m.attachments[j].ID.String()
	}
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" {
		code = codeOf(domain.CheckAttachmentEdit(in.Edit))
	}
	if code == "" && j < 0 {
		code = domain.CodeNotFound
	}
	if code == "" && m.attachments[j].AddedBy != c.ActorID && m.admits(rt, c, domain.CapAdmin) != "" {
		code = domain.CodeForbidden
	}
	before := m.written()
	got, err := m.h.UpdateAttachment(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "attachment.update", err, code)
		m.nothingWritten(rt, before, "a refused attachment.update")
		return
	}
	m.changed(rt, before, change{j: j, want: in.Edit.Edited(m.attachments[j]), got: got, err: err, op: ops.OpAttachmentUpdate})
}

// The model's attachment.remove: the actor who added an attachment, or an admin, hides it; a
// second removal changes nothing.
func (m *model) attachmentRemove(rt *rapid.T) {
	c := caller(rt)
	in := ops.AttachmentRemove{Attachment: "nope"}
	j := -1
	if len(m.attachments) > 0 && !sometimes(rt, 6, "an unknown attachment") {
		j = rapid.IntRange(0, len(m.attachments)-1).Draw(rt, "attachment")
		in.Attachment = m.attachments[j].ID.String()
	}
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" && j < 0 {
		code = domain.CodeNotFound
	}
	if code == "" && m.attachments[j].AddedBy != c.ActorID && m.admits(rt, c, domain.CapAdmin) != "" {
		code = domain.CodeForbidden
	}
	before := m.written()
	got, err := m.h.RemoveAttachment(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "attachment.remove", err, code)
		m.nothingWritten(rt, before, "a refused attachment.remove")
		return
	}
	want := m.attachments[j]
	if want.RemovedAt == nil {
		at := domain.StorageTime(m.h.Clock.Now())
		want.RemovedAt, want.RemovedBy = &at, &c.ActorID
	}
	m.changed(rt, before, change{j: j, want: want, got: got, err: err, op: ops.OpAttachmentRemove})
}

// change is one change of the model's attachment j: what the model wants it to be and what the
// operation answered.
type change struct {
	j    int
	want domain.Attachment
	got  ops.AttachmentChanged
	err  error
	op   string
}

// changed holds an attachment's change to the model's: the attachment as want, and one event on
// its task, which keeps its version, when anything changed; none otherwise.
func (m *model) changed(rt *rapid.T, before written, c change) {
	if c.err != nil || !reflect.DeepEqual(c.got.Attachment, c.want) {
		rt.Fatalf("%s answered %+v (error %v); want %+v", c.op, c.got.Attachment, c.err, c.want)
	}
	if reflect.DeepEqual(c.want, m.attachments[c.j]) {
		m.nothingWritten(rt, before, c.op+" that changes nothing")
		return
	}
	for i, t := range m.tasks {
		if t.ID == c.want.TaskID {
			m.attached(rt, before, i, c.got)
		}
	}
	m.events[len(m.events)-1].action = c.op
	m.attachments[c.j] = c.got.Attachment
}
