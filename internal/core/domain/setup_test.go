package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// refusedOn asserts err is the refusal code naming field.
func refusedOn(t *testing.T, err error, code domain.Code, field string) {
	t.Helper()
	var r *domain.RefusalError
	if !errors.As(err, &r) || r.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
	if len(r.Fields) == 0 || r.Fields[0].Field != field {
		t.Fatalf("want the refusal to name %s, got %+v", field, r.Fields)
	}
}

func TestSlugValid(t *testing.T) {
	for s, want := range map[string]bool{
		"owner": true, "worker-1": true, "1st": true, "": false, "-a": false, "Owner": false, "a_b": false,
		"a.b": false, "é": false, strings.Repeat("a", 50): true, strings.Repeat("a", 51): false,
	} {
		if got := domain.SlugValid(s); got != want {
			t.Errorf("SlugValid(%q) = %v", s, got)
		}
	}
}
