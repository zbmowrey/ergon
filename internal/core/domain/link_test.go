package domain_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckLinkInputNamesTheFieldAndTheRule(t *testing.T) {
	for _, c := range []struct {
		name  string
		in    domain.LinkInput
		field string
		code  domain.FieldCode
	}{
		{"a dependency", domain.LinkInput{From: "ERG-1", To: "ERG-2", Kind: "depends_on", Note: new("first the schema")}, "", ""},
		{"every kind", domain.LinkInput{From: "ERG-1", To: "ERG-2", Kind: "follow_up_of"}, "", ""},
		{"no from", domain.LinkInput{To: "ERG-2", Kind: "related_to"}, "from", domain.FieldRequired},
		{"no to", domain.LinkInput{From: "ERG-1", Kind: "related_to"}, "to", domain.FieldRequired},
		{"no kind", domain.LinkInput{From: "ERG-1", To: "ERG-2"}, "kind", domain.FieldRequired},
		{"another kind", domain.LinkInput{From: "ERG-1", To: "ERG-2", Kind: "blocks"}, "kind", domain.FieldNotAllowed},
		{"a note of two lines", domain.LinkInput{From: "ERG-1", To: "ERG-2", Kind: "supersedes", Note: new("a\nb")}, "note", domain.FieldMalformed},
		{"a long note", domain.LinkInput{From: "ERG-1", To: "ERG-2", Kind: "duplicate_of", Note: new(strings.Repeat("x", domain.LineMax+1))}, "note", domain.FieldTooLong},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := domain.CheckLinkInput(c.in)
			r, refused := domain.RefusalOf(err)
			if c.field == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if !refused || r.Code != domain.CodeValidationFailed || len(r.Fields) != 1 || r.Fields[0].Field != c.field || r.Fields[0].Code != c.code {
				t.Fatalf("got %v; want one problem of %s, %s", err, c.field, c.code)
			}
		})
	}
}

// P-14 criterion 3 in the domain: a task cannot link to itself.
func TestCheckLinkEndsRefusesATaskLinkedToItself(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	if err := domain.CheckLinkEnds(a, b); err != nil {
		t.Fatalf("two tasks refused: %v", err)
	}
	r, ok := domain.RefusalOf(domain.CheckLinkEnds(a, a))
	if !ok || r.Code != domain.CodeValidationFailed || r.Fields[0].Field != "to" || r.Fields[0].Code != domain.FieldNotAllowed {
		t.Fatalf("a self link: %v", r)
	}
}

func TestNewLinkKeepsRelatedToWithTheSmallerIDFirst(t *testing.T) {
	small, big := uuid.MustParse("00000000-0000-7000-8000-000000000001"), uuid.MustParse("00000000-0000-7000-8000-000000000002")
	now := time.Date(2026, 12, 13, 1, 2, 3, 456789123, time.UTC)
	if l := domain.NewLink(domain.Link{From: big, To: small, Kind: domain.LinkRelatedTo, CreatedAt: now}); l.From != small || l.To != big {
		t.Errorf("related_to from the bigger id: %v -> %v", l.From, l.To)
	}
	if l := domain.NewLink(domain.Link{From: big, To: small, Kind: domain.LinkDependsOn, CreatedAt: now}); l.From != big || l.To != small || !l.CreatedAt.Equal(domain.StorageTime(now)) {
		t.Errorf("depends_on keeps its direction and the stored time: %+v", l)
	}
}

// P-14 criterion 4 in the domain: the removal's event keeps what the link was (LK-4).
func TestLinkChangesKeepWhatTheLinkWas(t *testing.T) {
	l := domain.NewLink(domain.Link{ID: uuid.New(), From: uuid.New(), To: uuid.New(), Kind: domain.LinkSupersedes, Note: new("v2"), CreatedAt: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)})
	added, removed := domain.LinkChanges(l, false), domain.LinkChanges(l, true)
	if len(added) != 4 || len(removed) != 4 {
		t.Fatalf("added %v, removed %v", added, removed)
	}
	for i := range added {
		if string(added[i].Before) != "null" || string(removed[i].After) != "null" || string(added[i].After) != string(removed[i].Before) {
			t.Errorf("%s: added %s -> %s, removed %s -> %s", added[i].Field, added[i].Before, added[i].After, removed[i].Before, removed[i].After)
		}
	}
	var kind string
	if err := json.Unmarshal(removed[2].Before, &kind); err != nil || removed[2].Field != "kind" || kind != "supersedes" {
		t.Errorf("the kind removed: %v %q %v", removed[2], kind, err)
	}
}

// LK-2's walk: the shortest chain of depends_on links, or none.
func TestDependencyPathIsTheShortestChain(t *testing.T) {
	ids := make([]uuid.UUID, 5)
	for i := range ids {
		ids[i] = uuid.New()
	}
	deps := map[uuid.UUID][]uuid.UUID{ids[0]: {ids[1], ids[2]}, ids[1]: {ids[3]}, ids[2]: {ids[3], ids[0]}, ids[3]: {ids[4]}}
	next := func(id uuid.UUID) ([]uuid.UUID, error) { return deps[id], nil }
	if got, err := domain.DependencyPath(ids[0], ids[4], next); err != nil || !slices.Equal(got, []uuid.UUID{ids[0], ids[1], ids[3], ids[4]}) {
		t.Errorf("0 to 4: %v %v", got, err)
	}
	if got, err := domain.DependencyPath(ids[4], ids[0], next); err != nil || got != nil {
		t.Errorf("4 to 0: %v %v", got, err)
	}
	boom := errors.New("store down")
	if _, err := domain.DependencyPath(ids[0], ids[4], func(uuid.UUID) ([]uuid.UUID, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Errorf("a failed read: %v", err)
	}
}

// P-14 criterion 2 in the domain: the refusal names the loop as keys in order.
func TestCycleRefusalNamesTheLoop(t *testing.T) {
	r, ok := domain.RefusalOf(domain.CycleRefusal([]string{"ERG-1", "ERG-2", "ERG-1"}))
	if !ok || r.Code != domain.CodeCycle || len(r.Cycle) != 3 || !strings.Contains(r.Detail, "ERG-1 -> ERG-2 -> ERG-1") {
		t.Fatalf("%v", r)
	}
	id := uuid.New()
	if r, ok := domain.RefusalOf(domain.DuplicateLinkRefusal(id)); !ok || r.Code != domain.CodeDuplicate || r.Existing != id.String() {
		t.Fatalf("%v", r)
	}
}
