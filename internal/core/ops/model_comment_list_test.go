package ops_test

import (
	"context"
	"reflect"
	"slices"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's comment.list (TS-2, W2-31): a page of a filed task's comments, or of one that is
// not there, of a kind or of all, later than a time or not, after a comment of the task or of
// another. It writes nothing, and answers the model's comments of the task in the order they were
// added, or the other way round.
func (m *model) commentList(rt *rapid.T) {
	c := caller(rt)
	in := ops.CommentList{Task: "ERG-404", Limit: rapid.IntRange(0, 3).Draw(rt, "limit")}
	i := -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	if sometimes(rt, 3, "a kind") {
		in.Kinds = []string{rapid.SampledFrom([]string{domain.CommentNote, domain.CommentTried, "question"}).Draw(rt, "kind")}
	}
	var after *domain.Comment
	if len(m.comments) > 0 && sometimes(rt, 3, "a cursor") {
		cm := rapid.SampledFrom(m.comments).Draw(rt, "cursor")
		after, in.Cursor = &cm, cm.ID.String()
	}
	if sometimes(rt, 3, "newest first") {
		in.Order = ops.CommentOrderNewest
	}
	if len(m.comments) > 0 && sometimes(rt, 3, "a time") {
		in.After = new(rapid.SampledFrom(m.comments).Draw(rt, "after").CreatedAt)
	}
	in.Attempt = m.drawAttemptRef(rt)
	code := m.commentListCode(rt, c, in, i, after)
	before := m.written()
	page, err := m.h.ListComments(context.Background(), c, in)
	m.nothingWritten(rt, before, "comment.list")
	if code != "" {
		refusedWith(rt, "comment.list", err, code)
		return
	}
	want := m.commentsOf(m.tasks[i].ID, in, after)
	limit := max(in.Limit, 1)
	if in.Limit == 0 {
		limit = ops.PageDefault
	}
	if err != nil || page.More != (len(want) > limit) || !reflect.DeepEqual(page.Comments, want[:min(len(want), limit)]) {
		rt.Fatalf("comment.list %+v answered %+v (error %v); the model holds %+v", in, page, err, want)
	}
}

// commentsOf are the model's comments on task as in asks for them, past the cursor's comment.
func (m *model) commentsOf(task [16]byte, in ops.CommentList, after *domain.Comment) []domain.Comment {
	out := []domain.Comment{}
	past := after == nil
	all := slices.Clone(m.comments)
	if in.Order == ops.CommentOrderNewest {
		slices.Reverse(all)
	}
	for _, cm := range all {
		if cm.TaskID == task && past && (in.Kinds == nil || slices.Contains(in.Kinds, cm.Kind)) && (in.After == nil || cm.CreatedAt.After(*in.After)) &&
			(in.Attempt == "" || cm.AttemptID != nil && cm.AttemptID.String() == in.Attempt) {
			out = append(out, cm)
		}
		if after != nil && cm.ID == after.ID {
			past = true
		}
	}
	return out
}

// drawAttemptRef is sometimes the id of one of the attempts claims made, else "".
func (m *model) drawAttemptRef(rt *rapid.T) string {
	if len(m.attempts) == 0 || !sometimes(rt, 3, "an attempt") {
		return ""
	}
	return rapid.SampledFrom(m.attempts).Draw(rt, "of attempt").String()
}

// attemptOf says whether the attempt with id ref is one of task's.
func (m *model) attemptOf(ref string, task uuid.UUID) bool {
	a, err := m.h.Store.Attempt(context.Background(), uuid.MustParse(ref))
	return err == nil && a.TaskID == task
}

// commentListCode is the refusal the model expects of comment.list, in the core's order: the
// caller, the kind, the task, the attempt, then the cursor; "" for none.
func (m *model) commentListCode(rt *rapid.T, c domain.Caller, in ops.CommentList, i int, after *domain.Comment) domain.Code {
	switch code := m.admits(rt, c, domain.CapRead); {
	case code != "":
		return code
	case in.Kinds != nil && !domain.CommentKindValid(in.Kinds[0]):
		return domain.CodeValidationFailed
	case i < 0:
		return domain.CodeNotFound
	case in.Attempt != "" && !m.attemptOf(in.Attempt, m.tasks[i].ID):
		return domain.CodeNotFound
	case after != nil && after.TaskID != m.tasks[i].ID:
		return domain.CodeValidationFailed
	}
	return ""
}
