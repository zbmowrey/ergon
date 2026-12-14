package domain_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckDropNamesEachProblem(t *testing.T) {
	why, other, empty := "filed twice", "ERG-2", ""
	for _, c := range []struct {
		name   string
		in     domain.DropInput
		reason *string
		fields []string
	}{
		{"wont_do", domain.DropInput{Resolution: domain.ResolutionWontDo}, &why, nil},
		{"duplicate names the other", domain.DropInput{Resolution: domain.ResolutionDuplicate, OtherTask: &other}, &why, nil},
		{"superseded without the other", domain.DropInput{Resolution: domain.ResolutionSuperseded}, &why, []string{"other_task"}},
		{"duplicate with an empty other", domain.DropInput{Resolution: domain.ResolutionDuplicate, OtherTask: &empty}, &why, []string{"other_task"}},
		{"obsolete names an other", domain.DropInput{Resolution: domain.ResolutionObsolete, OtherTask: &other}, &why, []string{"other_task"}},
		{"completed", domain.DropInput{Resolution: domain.ResolutionCompleted}, &why, []string{"resolution"}},
		{"no resolution, no reason", domain.DropInput{}, nil, []string{"resolution", "reason"}},
		{"unknown resolution", domain.DropInput{Resolution: "later"}, &why, []string{"resolution"}},
		{"empty reason", domain.DropInput{Resolution: domain.ResolutionWontDo}, &empty, []string{"reason"}},
	} {
		err := domain.CheckDrop(c.in, c.reason)
		r, _ := domain.RefusalOf(err)
		var got []string
		if r != nil {
			for _, f := range r.Fields {
				got = append(got, f.Field)
			}
		}
		if len(got) != len(c.fields) || (err == nil) != (c.fields == nil) {
			t.Errorf("%s: %v, want problems on %v", c.name, err, c.fields)
			continue
		}
		for i := range got {
			if got[i] != c.fields[i] {
				t.Errorf("%s: problems on %v, want %v", c.name, got, c.fields)
			}
		}
	}
}

func TestDropLinkPointsAsTheLinkKindReads(t *testing.T) {
	dropped, other := uuid.New(), uuid.New()
	if l, ok := domain.DropLink(domain.ResolutionDuplicate, dropped, other); !ok || l.From != dropped || l.To != other || l.Kind != domain.LinkDuplicateOf {
		t.Errorf("duplicate: %+v %v; want the dropped task duplicate_of the other", l, ok)
	}
	if l, ok := domain.DropLink(domain.ResolutionSuperseded, dropped, other); !ok || l.From != other || l.To != dropped || l.Kind != domain.LinkSupersedes {
		t.Errorf("superseded: %+v %v; want the other task supersedes the dropped one", l, ok)
	}
	for _, r := range []domain.Resolution{domain.ResolutionWontDo, domain.ResolutionObsolete, domain.ResolutionCompleted} {
		if _, ok := domain.DropLink(r, dropped, other); ok {
			t.Errorf("%s makes a link", r)
		}
	}
	if domain.CheckDropOther(dropped, other) != nil || domain.CheckDropOther(dropped, dropped) == nil {
		t.Error("CheckDropOther: want the dropped task itself refused and another accepted")
	}
}
