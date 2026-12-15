package ops_test

import (
	"context"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's comment.edit (TS-2, CM-2): a comment or none, a body good or bad, a version right,
// stale or missing. An accepted edit with new words writes one event and signal, raises the
// comment's version, sets edited_at and leaves the task's version (CM-4); the same words write none.
func (m *model) commentEdit(rt *rapid.T) {
	c, j := caller(rt), -1
	in := ops.CommentEdit{Comment: uuid.Nil.String(), ExpectedVersion: new(int64(1))}
	if len(m.comments) > 0 && !sometimes(rt, 8, "an unknown comment") {
		j = rapid.IntRange(0, len(m.comments)-1).Draw(rt, "comment")
		in.Comment, in.ExpectedVersion = m.comments[j].ID.String(), new(m.comments[j].Version)
		if sometimes(rt, 6, "a stale version") {
			in.ExpectedVersion = new(int64(0))
		}
	}
	if sometimes(rt, 10, "no version") {
		in.ExpectedVersion = nil
	}
	in.Body = new(rapid.SampledFrom([]string{"Edited words", "We tried it", "", " "}).Draw(rt, "new body"))
	code, before := m.editRefusal(rt, c, in, j), m.written()
	got, err := m.h.EditComment(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "comment.edit", err, code)
		m.nothingWritten(rt, before, "a refused comment.edit")
		return
	}
	if err != nil {
		rt.Fatalf("comment.edit of %+v was refused: %v", in, err)
	}
	was, after := m.comments[j], m.written()
	if *in.Body == was.Body {
		m.nothingWritten(rt, before, "a comment.edit that changes nothing")
		return
	}
	i := m.taskIndex(was.TaskID)
	if after.events != before.events+1 || after.signals != before.signals+1 || got.Task.Version != m.tasks[i].Version ||
		got.Comment.Body != *in.Body || got.Comment.Version != was.Version+1 || got.Comment.EditedAt == nil {
		rt.Fatalf("comment.edit answered %+v for %+v after %d events", got, in, after.events-before.events)
	}
	m.tasks[i], m.comments[j] = got.Task, got.Comment
	m.events = append(m.events, modelEvent{task: was.TaskID, action: ops.OpCommentEdit, entity: domain.EntityComment})
}

// editRefusal is the pipeline's refusal of an edit of comment j (-1: none), in its order:
// capability, the input, the comment, its author, its version; "" when accepted.
func (m *model) editRefusal(rt *rapid.T, c domain.Caller, in ops.CommentEdit, j int) domain.Code {
	if code := m.admits(rt, c, domain.CapProduce); code != "" {
		return code
	}
	switch {
	case codeOf(domain.CheckCommentEdit(in.Body)) != "", in.ExpectedVersion == nil:
		return domain.CodeValidationFailed
	case j < 0:
		return domain.CodeNotFound
	case m.comments[j].Author != c.ActorID:
		return domain.CodeForbidden
	case *in.ExpectedVersion != m.comments[j].Version:
		return domain.CodeVersionConflict
	}
	return ""
}
