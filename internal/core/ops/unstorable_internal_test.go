package ops

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckStorableNamesTheMember(t *testing.T) {
	type input struct {
		Name  string   `json:"name"`
		Names []string `json:"names"`
		File  []byte   `json:"-"`
	}
	for _, c := range []struct {
		in    any
		field string
	}{
		{input{Name: "ok", File: []byte{0}}, ""},
		{input{Names: []string{"ok", "a" + string(rune(0))}}, "names"},
		{"a" + string(rune(0)), ""},
	} {
		err := checkStorable(c.in)
		ref, refused := domain.RefusalOf(err)
		switch _, text := c.in.(string); {
		case c.field == "" && !text && err != nil:
			t.Errorf("%q: %v", c.in, err)
		case (c.field != "" || text) && (!refused || ref.Fields[0].Field != c.field):
			t.Errorf("%q: %v, want a refusal naming %q", c.in, err, c.field)
		}
	}
	if checkStorable(func() {}) == nil {
		t.Error("an input that cannot be read is not passed on")
	}
}
