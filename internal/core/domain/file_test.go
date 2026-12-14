package domain_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

const goodSum = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

func TestCheckFileNamesTheFieldOrTheLimit(t *testing.T) {
	for _, c := range []struct {
		name  string
		in    domain.FileInput
		field string
		say   string // a word of the problem; "" when the input is valid
	}{
		{"a file", domain.FileInput{FileName: "log.txt", Size: 3, Digest: new(goodSum), Role: new("evidence")}, "", ""},
		{"no declared size", domain.FileInput{FileName: "log.txt", Size: -1}, "", ""},
		{"no name", domain.FileInput{FileName: " ", Size: 3}, "file_name", "required"},
		{"a name of two lines", domain.FileInput{FileName: "a\nb", Size: 3}, "file_name", "line"},
		{"a long name", domain.FileInput{FileName: strings.Repeat("x", domain.FileNameMax+1), Size: 3}, "file_name", "characters"},
		{"another role", domain.FileInput{FileName: "a", Size: 3, Role: new("boss")}, "role", "context"},
		{"a long title", domain.FileInput{FileName: "a", Size: 3, Title: new(strings.Repeat("x", domain.TitleMax+1))}, "title", "characters"},
		{"a blank description", domain.FileInput{FileName: "a", Size: 3, Description: new(" ")}, "description", "empty"},
		{"a digest in capitals", domain.FileInput{FileName: "a", Size: 3, Digest: new(strings.ToUpper(goodSum))}, "digest", "SHA-256"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := domain.CheckFile(c.in)
			if c.say == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			r, refused := domain.RefusalOf(err)
			if !refused || r.Code != domain.CodeValidationFailed || len(r.Fields) != 1 || r.Fields[0].Field != c.field || !strings.Contains(r.Fields[0].Problem, c.say) {
				t.Fatalf("got %v; want one problem of %s saying %q", err, c.field, c.say)
			}
		})
	}
}

func TestAFileOverTheLimitIsRefusedWithTheLimit(t *testing.T) {
	if err := domain.CheckFile(domain.FileInput{FileName: "a", Size: domain.FileMax}); err != nil {
		t.Fatalf("a file of exactly the limit was refused: %v", err)
	}
	r, ok := domain.RefusalOf(domain.CheckFile(domain.FileInput{FileName: "a", Size: domain.FileMax + 1}))
	if !ok || r.Code != domain.CodeLimitExceeded || r.Limit != domain.LimitFile || r.Max != domain.FileMax {
		t.Fatalf("a file one byte over: %+v, want limit_exceeded naming file and %d", r, domain.FileMax)
	}
}

func TestNewFileTakesItsTitleFromTheNameAndItsFieldsFromTheBytes(t *testing.T) {
	id, task, by := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	now := time.Date(2026, 12, 14, 1, 2, 3, 456789123, time.UTC)
	f := domain.StoredFile{ID: id, MediaType: "text/plain; charset=utf-8", Size: 3, SHA256: goodSum}
	a := domain.NewFile(task, by, domain.FileInput{FileName: "log.txt"}, f, now)
	if a.ID != id || a.Kind != domain.AttachmentFile || a.Role != domain.RoleContext || *a.Title != "log.txt" || *a.FileName != "log.txt" ||
		*a.MediaType != f.MediaType || *a.SizeBytes != 3 || *a.SHA256 != goodSum || !a.CreatedAt.Equal(domain.StorageTime(now)) {
		t.Fatalf("NewFile: %+v", a)
	}
	b := domain.NewFile(task, by, domain.FileInput{FileName: "log.txt", Title: new("The log"), Role: new("evidence")}, f, now)
	if *b.Title != "The log" || b.Role != domain.RoleEvidence {
		t.Fatalf("NewFile with a title and role: %+v", b)
	}
	changes := domain.AttachmentChanges(a)
	var names []string
	for _, c := range changes {
		names = append(names, c.Field)
	}
	if got := strings.Join(names, " "); got != "kind role title file_name media_type size_bytes sha256" {
		t.Errorf("a file's event records %q", got)
	}
}

func TestCheckAttachmentEditTakesTitleDescriptionAndRole(t *testing.T) {
	for _, c := range []struct {
		name  string
		set   map[string]*string
		field string // "" when the edit is valid
	}{
		{"a title", map[string]*string{"title": new("New")}, ""},
		{"a cleared description", map[string]*string{"description": nil}, ""},
		{"a role", map[string]*string{"role": new("other")}, ""},
		{"nothing", map[string]*string{}, "attachment"},
		{"a cleared role", map[string]*string{"role": nil}, "role"},
		{"another role", map[string]*string{"role": new("boss")}, "role"},
		{"a long title", map[string]*string{"title": new(strings.Repeat("x", domain.TitleMax+1))}, "title"},
		{"a blank description", map[string]*string{"description": new(" ")}, "description"},
		{"the url", map[string]*string{"url": new("https://example.test")}, "url"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := domain.CheckAttachmentEdit(domain.AttachmentEdit{Set: c.set})
			r, refused := domain.RefusalOf(err)
			switch {
			case c.field == "" && err != nil:
				t.Fatalf("refused: %v", err)
			case c.field != "" && (!refused || len(r.Fields) != 1 || r.Fields[0].Field != c.field):
				t.Fatalf("got %v; want one problem of %s", err, c.field)
			}
		})
	}
}

func TestAnEditRecordsOnlyWhatChanged(t *testing.T) {
	was := domain.Attachment{Kind: domain.AttachmentLink, Role: domain.RoleContext, Title: new("Old"), Description: new("Why")}
	e := domain.AttachmentEdit{Set: map[string]*string{"title": new("New"), "description": nil, "role": new("context")}}
	now := e.Edited(was)
	if *now.Title != "New" || now.Description != nil || now.Role != domain.RoleContext {
		t.Fatalf("Edited: %+v", now)
	}
	removed := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	now.RemovedAt = &removed
	got, err := json.Marshal(domain.AttachmentEditChanges(was, now))
	want := `[{"field":"title","before":"Old","after":"New"},{"field":"description","before":"Why","after":null},` +
		`{"field":"removed_at","before":null,"after":"2026-12-14T00:00:00Z"}]`
	if err != nil || string(got) != want {
		t.Fatalf("changes:\n got %s\nwant %s", got, want)
	}
	if c := domain.AttachmentEditChanges(was, was); len(c) != 0 {
		t.Errorf("no change recorded %v", c)
	}
}

func TestAttachmentKindsAndRolesAreTheEnums(t *testing.T) {
	for _, k := range []string{"file", "link", "path", "commit", "pull_request", "knowledge"} {
		if !domain.AttachmentKindValid(k) {
			t.Errorf("kind %s refused", k)
		}
	}
	if domain.AttachmentKindValid("diary") || domain.AttachmentRoleValid("boss") || !domain.AttachmentRoleValid("other") {
		t.Error("an enum's values are wrong")
	}
}
