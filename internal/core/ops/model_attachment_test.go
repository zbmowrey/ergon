package ops_test

import (
	"context"
	"strings"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's attachment.add (TS-2, W2-32): good references and bad, for a filed task or one that
// is not there. An accepted call writes one event about the attachment on its task, moves the
// task's last_activity_at and last_event_seq, and leaves its version.
func (m *model) attachmentAdd(rt *rapid.T) {
	c := caller(rt)
	in := ops.AttachmentAdd{Task: "ERG-404", Attachment: attachmentInput(rt)}
	i := -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" {
		code = codeOf(domain.CheckAttachment(in.Attachment))
	}
	if code == "" && i < 0 {
		code = domain.CodeNotFound
	}
	before := m.written()
	got, err := m.h.AddAttachment(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "attachment.add", err, code)
		m.nothingWritten(rt, before, "a refused attachment.add")
		return
	}
	if err != nil {
		rt.Fatalf("attachment.add of %+v was refused: %v", in.Attachment, err)
	}
	if a := got.Attachment; a.Kind != in.Attachment.Kind || a.AddedBy != c.ActorID || (a.Role != domain.RoleContext && in.Attachment.Role == nil) {
		rt.Fatalf("attachment.add answered %+v for %+v", a, in.Attachment)
	}
	m.attached(rt, before, i, got)
	m.attachments = append(m.attachments, got.Attachment)
}

// attached holds an accepted attachment.add to one event and the answer to what was asked, and the
// model takes the task as answered.
func (m *model) attached(rt *rapid.T, before written, i int, got ops.AttachmentAdded) {
	after, was := m.written(), m.tasks[i]
	if after.events != before.events+1 || after.signals != before.signals+1 || after.tasks != before.tasks {
		rt.Fatalf("attachment.add wrote %d events and %d signals; want one of each", after.events-before.events, after.signals-before.signals)
	}
	if t := got.Task; t.Version != was.Version || t.LastEventSeq != after.events || !t.LastActivityAt.Equal(m.h.Clock.Now()) {
		rt.Fatalf("attachment.add answered the task at version %d, last_event_seq %d, last_activity_at %v; want %d, %d, %v",
			t.Version, t.LastEventSeq, t.LastActivityAt, was.Version, after.events, m.h.Clock.Now())
	}
	if got.Attachment.TaskID != was.ID {
		rt.Fatalf("attachment.add answered %+v for the task %s", got.Attachment, was.ID)
	}
	m.tasks[i] = got.Task
	m.events = append(m.events, modelEvent{task: was.ID, action: ops.OpAttachmentAdd, entity: domain.EntityAttachment})
}

// attachmentInput draws a reference: any kind of the enum and a few that are not, with the fields
// of each kind present, missing or in the wrong form.
func attachmentInput(rt *rapid.T) domain.AttachmentInput {
	in := domain.AttachmentInput{Kind: rapid.SampledFrom(strings.Fields("link path commit pull_request knowledge file nope")).Draw(rt, "kind")}
	for _, f := range []struct {
		field  **string
		name   string
		values []string
	}{
		{&in.URL, "url", []string{"https://example.com/a", "example.com/a", "ftp://example.com"}},
		{&in.Path, "path", []string{"docs/a.md", " "}},
		{&in.Repo, "repo", []string{"zbmowrey/ergon", "a\nb"}},
		{&in.Ref, "ref", []string{"0123abc", "main", "0123456789abcdef0123456789abcdef01234567"}},
		{&in.ExternalSystem, "external_system", []string{"know"}},
		{&in.ExternalID, "external_id", []string{"42", "x", "0"}},
		{&in.Title, "title", []string{"A label", strings.Repeat("x", domain.TitleMax+1)}},
		{&in.Role, "role", []string{"evidence", "other", "bad"}},
	} {
		if sometimes(rt, 2, "with "+f.name) {
			v := rapid.SampledFrom(f.values).Draw(rt, f.name)
			*f.field = &v
		}
	}
	return in
}
