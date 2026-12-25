package ops_test

import (
	"context"
	"reflect"
	"strings"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's comment.add (TS-2, W2-31): good comments and bad, for a filed task or one that is
// not there, replying to a comment of the task, of another task or of none. An accepted call
// writes one event about the comment on its task, moves the task's last_activity_at and
// last_event_seq, and leaves its version and status (CM-4).
func (m *model) commentAdd(rt *rapid.T) {
	c := caller(rt)
	in := ops.CommentAdd{Task: "ERG-404", Comment: commentInput(rt)}
	i := -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	elsewhere := m.drawReply(rt, &in, i)
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" {
		code = codeOf(domain.CheckComment(in.Comment))
	}
	switch {
	case code == "" && i < 0:
		code = domain.CodeNotFound
	case code == "" && elsewhere:
		code = domain.CodeValidationFailed
	}
	before := m.written()
	got, err := m.h.AddComment(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "comment.add", err, code)
		m.nothingWritten(rt, before, "a refused comment.add")
		return
	}
	if err != nil {
		rt.Fatalf("comment.add of %+v was refused: %v", in.Comment, err)
	}
	if cm := got.Comment; cm.Author != c.ActorID || cm.TaskID != m.tasks[i].ID || (in.Comment.Kind == nil && cm.Kind != domain.CommentNote) {
		rt.Fatalf("comment.add answered %+v for %+v", cm, in.Comment)
	}
	was := m.tasks[i]
	m.namesAttempt(rt, got.Comment, was, c)
	m.attached(rt, before, i, ops.AttachmentAdded{Task: got.Task, Attachment: domain.Attachment{TaskID: got.Comment.TaskID}})
	if got.Task.Status != was.Status {
		rt.Fatalf("comment.add moved the task from %s to %s", was.Status, got.Task.Status)
	}
	m.events[len(m.events)-1] = modelEvent{task: was.ID, action: ops.OpCommentAdd, entity: domain.EntityComment}
	m.comments = append(m.comments, got.Comment)
}

// namesAttempt wants cm to name the open attempt of t when c holds or claimed it, else none.
func (m *model) namesAttempt(rt *rapid.T, cm domain.Comment, t domain.Task, c domain.Caller) {
	want := t.CurrentAttemptID
	if want != nil {
		a, err := m.h.Store.Attempt(context.Background(), *want)
		if err != nil {
			rt.Fatalf("attempt %s: %v", want, err)
		}
		if !a.IsActor(c.ActorID) {
			want = nil
		}
	}
	if !reflect.DeepEqual(cm.AttemptID, want) {
		rt.Fatalf("comment.add names attempt %v; the model has %v", cm.AttemptID, want)
	}
}

// drawReply sometimes makes in reply to a comment: one of task i's, which is accepted, or one of
// another task's or of none, which is refused (elsewhere true). A reply_to that is not an id is
// commentInput's.
func (m *model) drawReply(rt *rapid.T, in *ops.CommentAdd, i int) (elsewhere bool) {
	if in.Comment.ReplyTo != nil || len(m.comments) == 0 || !sometimes(rt, 3, "a reply") {
		return false
	}
	cm := rapid.SampledFrom(m.comments).Draw(rt, "replied to")
	id := cm.ID
	if sometimes(rt, 6, "a comment that is not there") {
		id = uuid.Nil
	}
	ref := id.String()
	in.Comment.ReplyTo = &ref
	return i < 0 || id == uuid.Nil || cm.TaskID != m.tasks[i].ID
}

// commentInput draws a comment: any kind of the enum and one that is not, a body present, empty
// or too long, and now and then a reply_to that is not an id.
func commentInput(rt *rapid.T) domain.CommentInput {
	var in domain.CommentInput
	if sometimes(rt, 2, "with a kind") {
		k := rapid.SampledFrom(strings.Fields("note decision tried failed worked learned next question")).Draw(rt, "kind")
		in.Kind = &k
	}
	if !sometimes(rt, 10, "no body") {
		b := rapid.SampledFrom([]string{"We tried it", "", " ", strings.Repeat("x", domain.MarkdownMax+1)}).Draw(rt, "body")
		in.Body = &b
	}
	if sometimes(rt, 12, "a reply_to that is not an id") {
		in.ReplyTo = new("ERG-1")
	}
	return in
}
