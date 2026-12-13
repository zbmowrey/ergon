package domain_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// S-07 criterion 2 in the core: each failing field is named with its own code, from the one list
// both surfaces send, and a field over a size limit names the limit (S-08 criterion 1).
func TestS07_AC2_EachFailingFieldHasItsCode(t *testing.T) {
	in := domain.Input{
		"nope": "x", "title": strings.Repeat("t", domain.TitleMax+1), "type": "epic-ish", "effort": int64(9),
		"description": "", "tags": make([]string, 0), "custom": json.RawMessage("[]"), "due_at": nil,
	}
	tags := make([]string, domain.TagsMax+1)
	for i := range tags {
		tags[i] = "t" + strings.Repeat("x", i)
	}
	in["tags"] = tags
	r, ok := domain.RefusalOf(domain.CheckInput(in, domain.WriterProducer))
	if !ok || r.Code != domain.CodeValidationFailed {
		t.Fatalf("want validation_failed, got %v", r)
	}
	want := map[string]domain.FieldCode{
		"nope": domain.FieldUnknown, "title": domain.FieldTooLong, "type": domain.FieldNotAllowed,
		"effort": domain.FieldOutOfRange, "description": domain.FieldMalformed, "tags": domain.FieldTooLong,
		"custom": domain.FieldWrongType,
	}
	got := map[string]domain.FieldCode{}
	for _, f := range r.Fields {
		got[f.Field] = f.Code
	}
	for field, code := range want {
		if got[field] != code {
			t.Errorf("%s: code %q, want %q (all: %+v)", field, got[field], code, r.Fields)
		}
	}
	for _, f := range r.Fields {
		if f.Field == "title" && f.Max != domain.TitleMax || f.Field == "tags" && f.Max != domain.TagsMax {
			t.Errorf("%s names the limit %d", f.Field, f.Max)
		}
	}
}

// Every field problem the domain's validators give carries a code of FieldCodes, so neither
// surface can send an entry without one.
func TestEveryFieldProblemHasAKnownCode(t *testing.T) {
	long := strings.Repeat("x", 600)
	errs := []error{
		domain.CheckInput(domain.Input{"title": nil, "status": "done"}, domain.WriterProducer),
		domain.CheckInput(domain.Input{"title": 7, "due_at": nil}, domain.WriterProducer),
		domain.CheckNewTask(domain.Input{}, domain.WriterProducer),
		domain.CheckActorSave(domain.ActorSave{Handle: "Bad Handle", DisplayName: long, Kind: domain.ActorSystem}),
		domain.CheckActorSave(domain.ActorSave{Handle: "me", DisplayName: "x\ny", Kind: domain.ActorHuman, AgentKind: new("a")}),
		domain.CheckActorSave(domain.ActorSave{Handle: "a", DisplayName: "a", Kind: "robot", Capabilities: []domain.Capability{"fly"}}),
		domain.CheckActorSave(domain.ActorSave{Handle: "a", DisplayName: "a", Kind: domain.ActorAgent}),
		domain.CheckLaneSave(domain.LaneSave{Key: "x", Name: "", AcceptsFrom: []string{"x"}, LeaseSeconds: new(int64(0)), Position: new(int64(-1))}),
		domain.CheckLaneSave(domain.LaneSave{Key: "Bad", Name: "n", AcceptsFrom: []string{"No"}}),
		domain.CheckTagPatch(domain.TagPatch{"color": new("red"), "size": nil, "description": new(long)}),
		domain.CheckTagPatch(domain.TagPatch{"name": new("n")}),
		domain.CheckCredentialIssue(domain.CredentialIssue{Actor: "No One", Name: "n"}),
		domain.CheckCredentialIssue(domain.CredentialIssue{Actor: "a", Name: "n", Scopes: []domain.Capability{"fly"}}),
		domain.CheckReason(new(strings.Repeat("r", domain.MarkdownMax+1))),
		domain.CheckSession(domain.Caller{SessionRef: long}),
	}
	for i, err := range errs {
		r, ok := domain.RefusalOf(err)
		if !ok || len(r.Fields) == 0 {
			t.Errorf("case %d: want a refusal naming fields, got %v", i, err)
			continue
		}
		for _, f := range r.Fields {
			if !slices.Contains(domain.FieldCodes(), f.Code) || f.Problem == "" {
				t.Errorf("case %d: field %s has code %q (%s)", i, f.Field, f.Code, f.Problem)
			}
			if (f.Code == domain.FieldTooLong) != (f.Max > 0) {
				t.Errorf("case %d: field %s: code %s with max %d", i, f.Field, f.Code, f.Max)
			}
		}
	}
}
