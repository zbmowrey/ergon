package domain_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestTaskKeyRoundTrips(t *testing.T) {
	for _, n := range []int64{1, 9, 142, 1 << 40} {
		key := domain.TaskKey("ERG", n)
		got, ok := domain.TaskNumberOf("ERG", key)
		if !ok || got != n {
			t.Errorf("%s: read back %d %v", key, got, ok)
		}
	}
	if got, ok := domain.TaskNumberOf("ERG", "erg-12"); !ok || got != 12 {
		t.Errorf("the prefix is matched without case: %d %v", got, ok)
	}
}

func TestTaskNumberOfRefusesWhatIsNotAKey(t *testing.T) {
	for _, ref := range []string{"", "ERG", "ERG-", "ERG-0", "ERG--1", "ERG-01", "ERG-1x", "OTHER-1", "ERG 1", "ERG-99999999999999999999"} {
		if n, ok := domain.TaskNumberOf("ERG", ref); ok {
			t.Errorf("%q read as task %d", ref, n)
		}
	}
}

func TestCheckReason(t *testing.T) {
	if err := domain.CheckReason(nil); err != nil {
		t.Errorf("no reason: %v", err)
	}
	if err := domain.CheckReason(new("because\nof this")); err != nil {
		t.Errorf("a reason of two lines: %v", err)
	}
	for _, bad := range []string{"", "  ", "\xff", strings.Repeat("x", domain.MarkdownMax+1)} {
		r, ok := domain.RefusalOf(domain.CheckReason(&bad))
		if !ok || r.Code != domain.CodeValidationFailed || r.Fields[0].Field != "reason" {
			t.Errorf("reason %.10q: %v", bad, r)
		}
	}
}
