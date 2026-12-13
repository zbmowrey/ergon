package domain_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestOwnerWordsAreWriteOnceForAgents(t *testing.T) {
	words := "the owner's words"
	set := &domain.Task{OwnerWords: &words}
	cases := []struct {
		name    string
		stored  *domain.Task
		in      domain.Input
		byOwner bool
		refused bool
	}{
		{"an agent sets words the task lacks", &domain.Task{}, domain.Input{"owner_words": "new"}, false, false},
		{"an agent changes set words", set, domain.Input{"owner_words": "other"}, false, true},
		{"an agent clears set words", set, domain.Input{"owner_words": nil}, false, true},
		{"an agent sends the same words", set, domain.Input{"owner_words": words}, false, false},
		{"an agent changes another field", set, domain.Input{"title": "t"}, false, false},
		{"the owner changes set words", set, domain.Input{"owner_words": "other"}, true, false},
		{"the owner clears set words", set, domain.Input{"owner_words": nil}, true, false},
	}
	for _, c := range cases {
		err := domain.CheckOwnerWords(c.stored, c.in, c.byOwner)
		r, ok := domain.RefusalOf(err)
		switch {
		case c.refused && (!ok || r.Code != domain.CodeFieldNotWritable || len(r.Fields) != 1 ||
			r.Fields[0].Field != "owner_words" || r.Fields[0].Code != domain.FieldNotWritable):
			t.Errorf("%s: got %v, want field_not_writable naming owner_words", c.name, err)
		case !c.refused && err != nil:
			t.Errorf("%s: refused: %v", c.name, err)
		}
	}
}
