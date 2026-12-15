package ops_test

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's admin.redact (TS-2, W3-09): an admin replaces a field of a task, comment or
// attachment with the marker; a file's content loses its bytes. Every accepted call writes one
// event on the row's task, even when the row's field was already null (W3-09b); a task's field
// moves its version, a comment's or attachment's does not (W2-32c).
func (m *model) adminRedact(rt *rapid.T) {
	c := setupCaller(rt)
	in := ops.RedactInput{
		Entity: rapid.SampledFrom([]domain.Entity{domain.EntityTask, domain.EntityComment, domain.EntityAttachment, domain.EntityLane}).Draw(rt, "entity"),
		Field:  rapid.SampledFrom([]string{"description", "owner_words", "title", "body", "content", "file_name", "priority", "external_ref"}).Draw(rt, "field"),
		ID:     "nope",
	}
	if !sometimes(rt, 6, "no reason") {
		in.Reason = new("pasted by mistake")
	}
	row := m.redactRow(rt, &in)
	code := m.admits(rt, c, domain.CapAdmin)
	if code == "" {
		code = codeOf(domain.CheckRedaction(in.Entity, in.Field, in.Reason))
	}
	if code == "" && row < 0 {
		code = domain.CodeNotFound
	}
	before := m.written()
	got, err := m.h.Redact(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "admin.redact", err, code)
		m.nothingWritten(rt, before, "a refused admin.redact")
		return
	}
	after := m.written()
	if err != nil || after.events != before.events+1 || after.signals != before.signals+1 || got.EventSeq != after.events || got.Field != in.Field {
		rt.Fatalf("admin.redact of %+v answered %+v (error %v), wrote %d events; want one, its seq answered", in, got, err, after.events-before.events)
	}
	m.redacted(rt, in, row, got)
}

// redactRow points in at a row of its entity the model holds, now and then at none, and says
// which (-1: none).
func (m *model) redactRow(rt *rapid.T, in *ops.RedactInput) int {
	n := map[domain.Entity]int{domain.EntityTask: len(m.tasks), domain.EntityComment: len(m.comments), domain.EntityAttachment: len(m.attachments)}[in.Entity]
	if n == 0 || sometimes(rt, 8, "an unknown row") {
		return -1
	}
	j := rapid.IntRange(0, n-1).Draw(rt, "row")
	in.ID = m.rowRef(in.Entity, j)
	return j
}

// rowRef names the model's row j of entity: a task by its key, a comment or attachment by its id.
func (m *model) rowRef(entity domain.Entity, j int) string {
	if entity == domain.EntityTask {
		return m.tasks[j].Key
	}
	if entity == domain.EntityComment {
		return m.comments[j].ID.String()
	}
	return m.attachments[j].ID.String()
}

// redacted applies an accepted redaction to the model: the row's field is the marker, and the
// task reads as task.get answers it now, at the version the redaction left.
func (m *model) redacted(rt *rapid.T, in ops.RedactInput, row int, got ops.Redaction) {
	now := m.h.Clock.Now()
	task := m.redactInModel(in, row, now)
	i := slices.IndexFunc(m.tasks, func(t domain.Task) bool { return t.ID == task })
	was := m.tasks[i]
	read, err := m.h.GetTask(context.Background(), ownerAPI, was.Key)
	wantVersion := was.Version
	if in.Entity == domain.EntityTask {
		wantVersion++
		want := was
		domain.RedactTask(&want, in.Field)
		if f, _ := domain.RedactableTaskField(in.Field); !sameField(f, &want, &read) {
			rt.Fatalf("admin.redact of %s left %v; want %v", in.Field, f.Get(&read), f.Get(&want))
		}
	}
	if err != nil || read.Version != wantVersion || read.LastEventSeq != got.EventSeq || !read.LastActivityAt.Equal(now) {
		rt.Fatalf("after admin.redact the task is at version %d, last_event_seq %d (error %v); want %d, %d", read.Version, read.LastEventSeq, err, wantVersion, got.EventSeq)
	}
	m.tasks[i] = read
	m.events = append(m.events, modelEvent{task: task, action: ops.OpAdminRedact, entity: in.Entity})
}

// redactInModel replaces the field in the model's row and returns the row's task.
func (m *model) redactInModel(in ops.RedactInput, row int, now time.Time) uuid.UUID {
	if in.Entity == domain.EntityTask {
		return m.tasks[row].ID
	}
	if in.Entity == domain.EntityComment {
		m.comments[row].Body = domain.RedactedMarker
		return m.comments[row].TaskID
	}
	m.attachments[row] = domain.RedactAttachment(m.attachments[row], in.Field, now)
	return m.attachments[row].TaskID
}

func sameField(f domain.Field, a, b *domain.Task) bool {
	x, y := f.Get(a), f.Get(b)
	return x == y
}
