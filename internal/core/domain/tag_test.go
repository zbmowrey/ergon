package domain_test

import (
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
