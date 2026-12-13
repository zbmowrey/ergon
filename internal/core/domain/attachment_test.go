package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckAttachmentNamesTheFieldAndTheFormItExpects(t *testing.T) {
	long := strings.Repeat("x", domain.LineMax+1)
	for _, c := range []struct {
		name  string
		in    domain.AttachmentInput
		field string
		code  domain.FieldCode
		say   string // a word of the problem; "" when the input is valid
	}{
		{"a link", domain.AttachmentInput{Kind: "link", URL: new("https://example.test/a?b=1#c")}, "", "", ""},
		{"a link with no scheme", domain.AttachmentInput{Kind: "link", URL: new("example.test/a")}, "url", domain.FieldMalformed, "scheme"},
		{"a link to a file scheme", domain.AttachmentInput{Kind: "link", URL: new("file:///etc/hosts")}, "url", domain.FieldMalformed, "scheme"},
		{"a link with no host", domain.AttachmentInput{Kind: "link", URL: new("https:///a")}, "url", domain.FieldMalformed, "host"},
		{"a link with a space", domain.AttachmentInput{Kind: "link", URL: new("https://example.test/a b")}, "url", domain.FieldMalformed, "scheme"},
		{"a link with no address", domain.AttachmentInput{Kind: "link"}, "url", domain.FieldRequired, "required"},
		{"a path", domain.AttachmentInput{Kind: "path", Path: new("docs/a.md"), Locator: new("L1-L9")}, "", "", ""},
		{"a path with none", domain.AttachmentInput{Kind: "path"}, "path", domain.FieldRequired, "required"},
		{"a commit", domain.AttachmentInput{Kind: "commit", Repo: new("o/r"), Ref: new("0123ABC")}, "", "", ""},
		{"a commit by a branch", domain.AttachmentInput{Kind: "commit", Repo: new("o/r"), Ref: new("main")}, "ref", domain.FieldMalformed, "hexadecimal"},
		{"a commit too short", domain.AttachmentInput{Kind: "commit", Repo: new("o/r"), Ref: new("abc12")}, "ref", domain.FieldMalformed, "hexadecimal"},
		{"a commit with no repo", domain.AttachmentInput{Kind: "commit", Ref: new("0123abc")}, "repo", domain.FieldRequired, "required"},
		{"a pull request by number", domain.AttachmentInput{Kind: "pull_request", Repo: new("o/r"), ExternalID: new("42")}, "", "", ""},
		{"a pull request by address", domain.AttachmentInput{Kind: "pull_request", URL: new("https://example.test/pull/42")}, "", "", ""},
		{"a pull request by neither", domain.AttachmentInput{Kind: "pull_request", Repo: new("o/r")}, "external_id", domain.FieldRequired, "required"},
		{"a pull request by a word", domain.AttachmentInput{Kind: "pull_request", Repo: new("o/r"), ExternalID: new("two")}, "external_id", domain.FieldMalformed, "digits"},
		{"a note", domain.AttachmentInput{Kind: "knowledge", ExternalSystem: new("know"), ExternalID: new("a-note")}, "", "", ""},
		{"a note with no system", domain.AttachmentInput{Kind: "knowledge", ExternalID: new("a-note")}, "external_system", domain.FieldRequired, "required"},
		{"no kind", domain.AttachmentInput{}, "kind", domain.FieldRequired, "required"},
		{"a file", domain.AttachmentInput{Kind: "file"}, "kind", domain.FieldNotAllowed, "attachment.upload"},
		{"another kind", domain.AttachmentInput{Kind: "diary"}, "kind", domain.FieldNotAllowed, "one of"},
		{"another role", domain.AttachmentInput{Kind: "path", Path: new("a"), Role: new("boss")}, "role", domain.FieldNotAllowed, "context"},
		{"a long label", domain.AttachmentInput{Kind: "path", Path: new("a"), Title: new(strings.Repeat("x", domain.TitleMax+1))}, "title", domain.FieldTooLong, "characters"},
		{"a long locator", domain.AttachmentInput{Kind: "path", Path: new("a"), Locator: new(long)}, "locator", domain.FieldTooLong, "characters"},
		{"a blank description", domain.AttachmentInput{Kind: "path", Path: new("a"), Description: new(" ")}, "description", domain.FieldMalformed, "empty"},
		{"a long description", domain.AttachmentInput{Kind: "path", Path: new("a"), Description: new(strings.Repeat("x", domain.MarkdownMax+1))}, "description", domain.FieldTooLong, "bytes"},
		{"a bad description", domain.AttachmentInput{Kind: "path", Path: new("a"), Description: new("\xff")}, "description", domain.FieldMalformed, "UTF-8"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := domain.CheckAttachment(c.in)
			r, refused := domain.RefusalOf(err)
			if c.say == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if !refused || r.Code != domain.CodeValidationFailed || len(r.Fields) != 1 || r.Fields[0].Field != c.field || r.Fields[0].Code != c.code || !strings.Contains(r.Fields[0].Problem, c.say) {
				t.Fatalf("got %v; want one problem of %s, %s, saying %q", err, c.field, c.code, c.say)
			}
		})
	}
}

func TestNewAttachmentDefaultsTheRoleAndTheEventListsWhatWasGiven(t *testing.T) {
	id, task, by := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	at := time.Date(2026, 12, 13, 9, 0, 0, 123456789, time.UTC)
	a := domain.NewAttachment(id, task, by, domain.AttachmentInput{Kind: "link", URL: new("https://example.test/a"), Title: new("A")}, at)
	if a.Role != domain.RoleContext || a.TaskID != task || a.AddedBy != by || !a.CreatedAt.Equal(domain.StorageTime(at)) {
		t.Errorf("attachment %+v", a)
	}
	var fields []string
	for _, c := range domain.AttachmentChanges(a) {
		if string(c.Before) != "null" {
			t.Errorf("%s: before %s, want null for a new row", c.Field, c.Before)
		}
		fields = append(fields, c.Field)
	}
	if got := strings.Join(fields, " "); got != "kind role title url" {
		t.Errorf("the event lists %q; want the fields with a value, in the model's order", got)
	}
	if b := domain.NewAttachment(id, task, by, domain.AttachmentInput{Kind: "path", Role: new("evidence")}, at); b.Role != domain.RoleEvidence {
		t.Errorf("role %s, want the one given", b.Role)
	}
}
