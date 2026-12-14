package domain_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func item(name, title string) domain.BatchItem {
	return domain.BatchItem{LocalName: name, Fields: domain.Input{"title": title}}
}

func fieldsOf(t *testing.T, err error) map[string]domain.FieldCode {
	t.Helper()
	r, ok := domain.RefusalOf(err)
	if !ok || r.Code != domain.CodeValidationFailed {
		t.Fatalf("want validation_failed, got %v", err)
	}
	out := map[string]domain.FieldCode{}
	for _, f := range r.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestCheckBatchAcceptsAPlanWithLocalReferences(t *testing.T) {
	child := item("b", "child")
	child.Parent = new("@a")
	child.Links = []domain.BatchLink{{Kind: domain.LinkDependsOn, To: "@a"}, {Kind: domain.LinkRelatedTo, To: "ERG-1"}}
	if err := domain.CheckBatch([]domain.BatchItem{item("a", "plan"), child}, domain.WriterProducer); err != nil {
		t.Fatal(err)
	}
}

func TestCheckBatchNamesEveryItemAndField(t *testing.T) {
	bad := item("b", " ")
	bad.Parent = new("@nobody")
	bad.Fields["parent_id"] = nil
	bad.Links = []domain.BatchLink{{Kind: "blocks", To: "@b"}, {To: ""}}
	long := item(strings.Repeat("x", domain.LocalNameMax+1), "t")
	got := fieldsOf(t, domain.CheckBatch([]domain.BatchItem{item("a", "ok"), bad, item("a", "again"), item("", "t"), item("@c", "t"), long}, domain.WriterProducer))
	for field, code := range map[string]domain.FieldCode{
		"items/1/title": domain.FieldMalformed, "items/1/parent": domain.FieldNoSuchRow, "items/1/links/0/kind": domain.FieldNotAllowed,
		"items/1/links/0/to": domain.FieldNotAllowed, "items/1/links/1/to": domain.FieldRequired, "items/1/links/1/kind": domain.FieldRequired,
		"items/2/local_name": domain.FieldTaken, "items/3/local_name": domain.FieldRequired, "items/4/local_name": domain.FieldMalformed,
		"items/5/local_name": domain.FieldTooLong,
	} {
		if got[field] != code {
			t.Errorf("%s: %q, want %q (all: %v)", field, got[field], code, got)
		}
	}
}

func TestCheckBatchHoldsTheCount(t *testing.T) {
	if got := fieldsOf(t, domain.CheckBatch(nil, domain.WriterProducer)); got["items"] != domain.FieldRequired {
		t.Errorf("no items: %v", got)
	}
	many := make([]domain.BatchItem, domain.BatchMax+1)
	for i := range many {
		many[i] = item("t"+strings.Repeat("i", i), "t")
	}
	if got := fieldsOf(t, domain.CheckBatch(many, domain.WriterProducer)); got["items"] != domain.FieldTooLong {
		t.Errorf("51 items: %v", got)
	}
	if err := domain.CheckBatch(many[:domain.BatchMax], domain.WriterProducer); err != nil {
		t.Errorf("50 items: %v", err)
	}
}

func TestBatchOrderFilesParentsFirstAndRefusesALoop(t *testing.T) {
	a, b, c := item("a", "t"), item("b", "t"), item("c", "t")
	a.Parent, b.Parent = new("@c"), new("ERG-1")
	order, err := domain.BatchOrder([]domain.BatchItem{a, b, c})
	if err != nil || len(order) != 3 || order[0] != 2 || order[1] != 0 || order[2] != 1 {
		t.Fatalf("order %v, %v; want [2 0 1]", order, err)
	}
	c.Parent = new("@a")
	got := fieldsOf(t, domain.CheckBatch([]domain.BatchItem{a, b, c}, domain.WriterProducer))
	if len(got) != 1 || got["items/0/parent"] != domain.FieldNotAllowed && got["items/2/parent"] != domain.FieldNotAllowed {
		t.Errorf("a parent loop: %v", got)
	}
}
