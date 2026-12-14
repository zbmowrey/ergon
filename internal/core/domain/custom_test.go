package domain_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func customObject(n int) json.RawMessage {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf("%q:%d", fmt.Sprintf("k%02d", i), i)
	}
	return json.RawMessage("{" + strings.Join(parts, ",") + "}")
}

func TestCustomHoldsAtMostFiftyKeys(t *testing.T) {
	f, _ := domain.FieldNamed("custom")
	if p := f.Check(customObject(domain.CustomKeysMax)); p != nil {
		t.Errorf("%d keys refused: %v", domain.CustomKeysMax, p)
	}
	p := f.Check(customObject(domain.CustomKeysMax + 1))
	if p == nil || p.Code != domain.FieldTooLong || p.Max != domain.CustomKeysMax || !strings.Contains(p.Problem, "51 keys") {
		t.Errorf("51 keys: %+v, want too_long naming the limit", p)
	}
}

func TestCustomRefusesAKeyNamedAsATaskField(t *testing.T) {
	f, _ := domain.FieldNamed("custom")
	for _, key := range []string{"title", "due_at", "Priority", "CUSTOM", "version"} {
		p := f.Check(json.RawMessage(`{"ok":1,"` + key + `":"x"}`))
		if p == nil || p.Code != domain.FieldNotAllowed || !strings.Contains(p.Problem, key) {
			t.Errorf("key %q: %+v, want not_allowed naming it", key, p)
		}
	}
	for _, key := range []string{"titles", "my_title", "ticket", "nested"} {
		if p := f.Check(json.RawMessage(`{"` + key + `":{"title":"inner keys are the caller's"}}`)); p != nil {
			t.Errorf("key %q refused: %v", key, p)
		}
	}
}
