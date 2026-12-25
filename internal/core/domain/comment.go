package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The comment kinds of 02#5 (comment_kind): a work log's entries. "Notes" in the owner's request
// are comments of kind note (02#8).
const (
	CommentNote     = "note"
	CommentDecision = "decision"
	CommentTried    = "tried"
	CommentFailed   = "failed"
	CommentWorked   = "worked"
	CommentLearned  = "learned"
	CommentNext     = "next"
)

// The names of a comment's fields (02#8), as the wire and the events carry them.
const (
	fieldBody    = "body"
	fieldReplyTo = "reply_to"
)

// commentKinds says the kinds in a field problem.
const commentKinds = "must be one of note, decision, tried, failed, worked, learned or next"

// Comment is a dated note on a task (02#8, P-10). It never changes the task's fields (CM-4) and
// is never deleted (CM-3). A correction is a new comment whose ReplyTo is the old one (P-10
// criterion 4). A nullable field is a pointer. AttemptID is the attempt its author was working
// when it was added; a comment stored before Ergon kept it has none.
type Comment struct {
	ID         uuid.UUID
	TaskID     uuid.UUID
	AttemptID  *uuid.UUID
	Author     uuid.UUID
	OnBehalfOf *uuid.UUID
	Kind       string
	Body       string
	ReplyTo    *uuid.UUID
	CreatedAt  time.Time
	EditedAt   *time.Time
	Version    int64
}

// CommentInput is what comment.add takes of the comment: the kind (note when nil), the body and
// the comment it answers or corrects, by id. A nil field is not given.
type CommentInput struct {
	Kind    *string
	Body    *string
	ReplyTo *string
}

// CheckCommentEdit is the validation of comment.edit's new body, as comment.add checks it.
func CheckCommentEdit(body *string) error {
	var p problems
	p.add(fieldBody, bodyProblem(body))
	return p.refusal("comment")
}

// EditedComment is c with its body replaced at now: edited_at is set and the version goes up by
// one (CM-2). The old body stays in the event.
func EditedComment(c Comment, body string, now time.Time) Comment {
	at := StorageTime(now)
	c.Body, c.EditedAt = body, &at
	c.Version++
	return c
}

// CommentEditChanges is what an event about an edited comment records (E-1): the body before and
// after, so the old text stays in the history (CM-2).
func CommentEditChanges(before, after Comment) []Change {
	return rowChanges(&row{names: []string{fieldBody}, values: map[string]any{fieldBody: before.Body}},
		row{names: []string{fieldBody}, values: map[string]any{fieldBody: after.Body}})
}

// CommentKindValid reports whether s is a value of comment_kind.
func CommentKindValid(s string) bool {
	switch s {
	case CommentNote, CommentDecision, CommentTried, CommentFailed, CommentWorked, CommentLearned, CommentNext:
		return true
	}
	return false
}

// CheckComment is the pure validation of comment.add's input (P-10 criterion 2): a kind of
// comment_kind, a body that is not empty and at most MarkdownMax bytes of UTF-8, and a reply_to
// that is a comment's id. Whether reply_to is a comment on the same task is the operation's check.
func CheckComment(in CommentInput) error {
	var p problems
	if in.Kind != nil && !CommentKindValid(*in.Kind) {
		p.add(fieldKind, bad(FieldNotAllowed, commentKinds))
	}
	p.add(fieldBody, bodyProblem(in.Body))
	if in.ReplyTo != nil {
		if _, err := uuid.Parse(*in.ReplyTo); err != nil {
			p.add(fieldReplyTo, bad(FieldMalformed, "must be a comment's id"))
		}
	}
	return p.refusal("comment")
}

// bodyProblem checks a comment's body: given, valid UTF-8, not blank, at most MarkdownMax bytes.
func bodyProblem(s *string) issue {
	switch {
	case s == nil:
		return bad(FieldRequired, "is required: the words of the comment")
	case !utf8.ValidString(*s):
		return bad(FieldMalformed, notUTF8)
	case strings.ContainsRune(*s, 0):
		return bad(FieldMalformed, hasNUL)
	case strings.TrimSpace(*s) == "":
		return bad(FieldMalformed, "is empty: a comment needs words")
	case len(*s) > MarkdownMax:
		return tooLong(MarkdownMax, "is longer than %d bytes")
	}
	return issue{}
}

// ReplyElsewhere is the refusal of a reply_to that names no comment on the task (02#8: "a
// comment on the same task").
func ReplyElsewhere() error {
	p := problems{bad(FieldNotAllowed, "must be a comment on the same task").of(fieldReplyTo)}
	return p.refusal("comment")
}

// NewComment is a checked input as the comment it makes on base, which holds what Ergon sets: the
// id, task, attempt, author, on_behalf_of (the owner's id when the caller speaks for the owner, A-3), the
// comment it replies to (already found on the task) and the time. The kind is note unless given;
// the version is 1.
func NewComment(base Comment, in CommentInput) Comment {
	base.Kind = CommentNote
	if in.Kind != nil {
		base.Kind = *in.Kind
	}
	if in.Body != nil {
		base.Body = *in.Body
	}
	base.CreatedAt = StorageTime(base.CreatedAt)
	base.Version = 1
	return base
}

// CommentChanges is what an event about a new comment records (E-1): its kind, body and the
// comment it replies to, before null. The author and on_behalf_of are the event's own.
func CommentChanges(c Comment) []Change {
	var reply any
	if c.ReplyTo != nil {
		reply = c.ReplyTo.String()
	}
	return rowChanges(nil, row{
		names:  []string{fieldKind, fieldBody, fieldReplyTo},
		values: map[string]any{fieldKind: c.Kind, fieldBody: c.Body, fieldReplyTo: reply},
	})
}
