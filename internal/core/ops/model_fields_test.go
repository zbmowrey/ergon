package ops_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The fields phase 2's later rows added to task.create and task.update (TS-2 audit, W2-41c): the
// two times (P-21, W2-39), custom (P-22, W2-40) and the routing fields of P-16 (W2-34). The model
// predicts their refusals with the domain's own checks (W2-41a), so drawing them is enough.

// timeValues are a time given in UTC, one in another zone (earlier than the first), one without
// a zone (refused) and null. A not_before of the first with a due_at of the second is refused.
var timeValues = []any{"2027-01-02T10:00:00Z", "2027-01-01T09:00:00-05:00", "2027-01-02T10:00:00", nil}

// customValues are an empty object, a key, a key that is a field's name in another case (refused),
// a field's name nested (allowed), not an object, and one key over the limit.
func customValues() []json.RawMessage {
	keys := make([]string, 0, domain.CustomKeysMax+1)
	for i := range domain.CustomKeysMax + 1 {
		keys = append(keys, fmt.Sprintf("%q:%d", fmt.Sprintf("k%d", i), i))
	}
	return []json.RawMessage{
		json.RawMessage("{}"), json.RawMessage(`{"sprint":3}`), json.RawMessage(`{"Title":"x"}`),
		json.RawMessage(`{"a":{"title":1}}`), json.RawMessage("[1]"), json.RawMessage("{" + strings.Join(keys, ",") + "}"),
	}
}

// laterFields sometimes adds to in the times, custom, reasoning_effort and requires_approval.
func laterFields(rt *rapid.T, in domain.Input) {
	for _, name := range []string{domain.FieldNotBefore, domain.FieldDueAt} {
		if sometimes(rt, 3, "with "+name) {
			in[name] = rapid.SampledFrom(timeValues).Draw(rt, name)
		}
	}
	if sometimes(rt, 4, "with custom") {
		in["custom"] = rapid.SampledFrom(customValues()).Draw(rt, "custom")
	}
	if sometimes(rt, 4, "with a reasoning effort") {
		in["reasoning_effort"] = rapid.SampledFrom([]any{"low", "max", "nope", nil}).Draw(rt, "reasoning effort")
	}
	if sometimes(rt, 6, "setting requires_approval") {
		in["requires_approval"] = rapid.Bool().Draw(rt, "requires approval")
	}
}

// seed files up to five good tasks before the drawn steps, through the same checks as task.create.
// Drawn alone, task.create is one action of forty and often refused, so a sequence held a task in
// about one step of ten and never more than three: the moves, links and closes had little to act
// on (W2-41c).
func (m *model) seed(rt *rapid.T) {
	for i := range rapid.IntRange(0, 5).Draw(rt, "seed tasks") {
		in := ops.TaskInput{Fields: domain.Input{
			"title":    fmt.Sprintf("seed %d", i),
			"priority": rapid.SampledFrom([]string{"normal", "high", "low", "urgent"}).Draw(rt, "seed priority"),
		}}
		if rapid.Bool().Draw(rt, "seed goal") {
			in.Fields["goal"] = "the goal"
		}
		if sometimes(rt, 3, "seed needing approval") {
			in.Fields["requires_approval"] = true
		}
		c := domain.Caller{ActorID: actorA, Surface: domain.SurfaceAPI, RequestID: "seed"}
		m.sent = append(m.sent, sent{c: c, in: in})
		m.send(rt, c, in)
	}
	m.seedNotes(rt)
}

// seedNotes adds up to five notes to the first task, so the summary view (P-20) has more notes than
// it shows: drawn alone, three comment.add calls rarely land on one task.
func (m *model) seedNotes(rt *rapid.T) {
	if len(m.tasks) == 0 {
		return
	}
	c := domain.Caller{ActorID: actorA, Surface: domain.SurfaceAPI, RequestID: "seed"}
	for i := range rapid.IntRange(0, 5).Draw(rt, "seed notes") {
		before := m.written()
		got, err := m.h.AddComment(context.Background(), c, ops.CommentAdd{Task: m.tasks[0].Key, Comment: domain.CommentInput{Body: new(fmt.Sprintf("note %d", i))}})
		if err != nil {
			rt.Fatalf("comment.add of a seed note was refused: %v", err)
		}
		m.attached(rt, before, 0, ops.AttachmentAdded{Task: got.Task, Attachment: domain.Attachment{TaskID: got.Comment.TaskID}})
		m.events[len(m.events)-1] = modelEvent{task: got.Comment.TaskID, action: ops.OpCommentAdd, entity: domain.EntityComment}
		m.comments = append(m.comments, got.Comment)
	}
}

// timesRefusal is the code SetFields gives in on a copy of t: P-21's due-before-not-before rule,
// judged in the unit once the input is valid ("" when it holds).
func timesRefusal(t domain.Task, in domain.Input) domain.Code {
	_, err := domain.SetFields(&t, in, domain.WriterProducer)
	return codeOf(err)
}
