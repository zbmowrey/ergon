package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func commentFields(t *testing.T, err error) map[string]domain.FieldCode {
	t.Helper()
	if err == nil {
		return nil
	}
	var r *domain.RefusalError
	if !errors.As(err, &r) || r.Code != domain.CodeValidationFailed {
		t.Fatalf("want validation_failed, got %v", err)
	}
	out := map[string]domain.FieldCode{}
	for _, f := range r.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestCheckCommentTakesEveryKindAndRefusesOthers(t *testing.T) {
	for _, k := range []string{"note", "decision", "tried", "failed", "worked", "learned", "next"} {
		if err := domain.CheckComment(domain.CommentInput{Kind: new(k), Body: new("words")}); err != nil {
			t.Errorf("kind %s: %v", k, err)
		}
	}
	got := commentFields(t, domain.CheckComment(domain.CommentInput{Kind: new("question"), Body: new("words")}))
	if got["kind"] != domain.FieldNotAllowed {
		t.Errorf("kind question: %v", got)
	}
}

func TestCheckCommentRefusesAMissingOrEmptyBody(t *testing.T) {
	cases := map[string]struct {
		body *string
		want domain.FieldCode
	}{
		"missing":   {nil, domain.FieldRequired},
		"empty":     {new(""), domain.FieldMalformed},
		"blank":     {new(" \n\t"), domain.FieldMalformed},
		"not utf-8": {new("\xff"), domain.FieldMalformed},
		"too long":  {new(strings.Repeat("a", domain.MarkdownMax+1)), domain.FieldTooLong},
	}
	for name, c := range cases {
		got := commentFields(t, domain.CheckComment(domain.CommentInput{Body: c.body}))
		if got["body"] != c.want {
			t.Errorf("%s: %v, want body %s", name, got, c.want)
		}
	}
	if err := domain.CheckComment(domain.CommentInput{Body: new(strings.Repeat("a", domain.MarkdownMax))}); err != nil {
		t.Errorf("a body of 64 KB: %v", err)
	}
}

func TestCheckCommentRefusesAReplyToThatIsNotAnID(t *testing.T) {
	got := commentFields(t, domain.CheckComment(domain.CommentInput{Body: new("b"), ReplyTo: new("ERG-1")}))
	if got["reply_to"] != domain.FieldMalformed {
		t.Errorf("reply_to: %v", got)
	}
	if err := domain.CheckComment(domain.CommentInput{Body: new("b"), ReplyTo: new(uuid.NewString())}); err != nil {
		t.Errorf("a comment's id: %v", err)
	}
	if got := commentFields(t, domain.ReplyElsewhere()); got["reply_to"] != domain.FieldNotAllowed {
		t.Errorf("ReplyElsewhere: %v", got)
	}
}

func TestNewCommentDefaultsToANoteAndRecordsItsFields(t *testing.T) {
	id, task, by, old := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Date(2026, 12, 14, 1, 2, 3, 456789123, time.UTC)
	c := domain.NewComment(domain.Comment{ID: id, TaskID: task, Author: by, CreatedAt: now}, domain.CommentInput{Body: new("first")})
	if c.Kind != domain.CommentNote || c.Body != "first" || c.Version != 1 || !c.CreatedAt.Equal(domain.StorageTime(now)) {
		t.Fatalf("NewComment: %+v", c)
	}
	if ch := domain.CommentChanges(c); len(ch) != 2 || ch[0].Field != "kind" || ch[1].Field != "body" {
		t.Errorf("changes of a note: %+v", ch)
	}
	fix := domain.NewComment(domain.Comment{ID: id, TaskID: task, Author: by, OnBehalfOf: &by, ReplyTo: &old, CreatedAt: now},
		domain.CommentInput{Kind: new("decision"), Body: new("fixed")})
	ch := domain.CommentChanges(fix)
	if len(ch) != 3 || ch[2].Field != "reply_to" || string(ch[2].After) != `"`+old.String()+`"` || fix.OnBehalfOf == nil {
		t.Errorf("changes of a correction: %+v", ch)
	}
}
