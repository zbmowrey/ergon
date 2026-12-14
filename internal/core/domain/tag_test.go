package domain_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckTagPatch(t *testing.T) {
	for name, c := range map[string]struct {
		in    domain.TagPatch
		code  domain.Code
		field string
	}{
		"description": {domain.TagPatch{"description": new("a\nb")}, domain.CodeValidationFailed, "description"},
		"color":       {domain.TagPatch{"color": new("red")}, domain.CodeValidationFailed, "color"},
		"color hex":   {domain.TagPatch{"color": new("#12345g")}, domain.CodeValidationFailed, "color"},
		"name":        {domain.TagPatch{"name": new("x")}, domain.CodeFieldNotWritable, "name"},
		"unknown":     {domain.TagPatch{"size": new("x")}, domain.CodeValidationFailed, "size"},
	} {
		t.Run(name, func(t *testing.T) { refusedOn(t, domain.CheckTagPatch(c.in), c.code, c.field) })
	}
	if err := domain.CheckTagPatch(domain.TagPatch{"description": new("Bugs"), "color": new("#A0b1C2")}); err != nil {
		t.Errorf("a good patch: %v", err)
	}
	if err := domain.CheckTagPatch(domain.TagPatch{"description": nil, "color": nil}); err != nil {
		t.Errorf("clearing both: %v", err)
	}
}

func TestTagNamesThatDifferInCaseOrSpacesAreOne(t *testing.T) {
	if got := domain.TagName("  Bug "); got != "bug" {
		t.Errorf("TagName: %q", got)
	}
	if !domain.TagValid(" Needs-Review ") || domain.TagValid("  ") || domain.TagValid("a b") {
		t.Error("TagValid reads the name without the spaces around it, and no further")
	}
	if got := domain.TagTask([]string{"bug"}, []string{" BUG", "ui ", "Ui"}, true); !slices.Equal(got, []string{"bug", "ui"}) {
		t.Errorf("tag: %v", got)
	}
	if got := domain.TagTask([]string{"bug", "ui"}, []string{" UI", "missing"}, false); !slices.Equal(got, []string{"bug"}) {
		t.Errorf("untag: %v", got)
	}
}

func TestCheckTagNames(t *testing.T) {
	many := make([]string, domain.TagNamesMax+1)
	for i := range many {
		many[i] = fmt.Sprintf("t%d", i)
	}
	for name, in := range map[string][]string{"none": {}, "too many": many, "malformed": {"ok", "not ok"}} {
		t.Run(name, func(t *testing.T) { refusedOn(t, domain.CheckTagNames(in), domain.CodeValidationFailed, "names") })
	}
	if err := domain.CheckTagNames(many[:domain.TagNamesMax]); err != nil {
		t.Errorf("30 names: %v", err)
	}
}

func TestUpdateTag(t *testing.T) {
	before := domain.Tag{Name: domain.TagName("Bug"), Description: new("old"), Color: new("#000000")}
	if before.Name != "bug" {
		t.Fatalf("name %q", before.Name)
	}
	after := domain.UpdateTag(before, domain.TagPatch{"description": nil})
	if after.Description != nil || after.Color == nil {
		t.Fatalf("after: %+v", after)
	}
	changes := domain.TagChanges(before, after)
	if len(changes) != 1 || changes[0].Field != "description" || string(changes[0].After) != "null" {
		t.Errorf("changes: %+v", changes)
	}
	recolored := domain.UpdateTag(after, domain.TagPatch{"color": new("#ffffff")})
	if *recolored.Color != "#ffffff" {
		t.Errorf("color: %+v", recolored)
	}
}
