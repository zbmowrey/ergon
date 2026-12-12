package domain_test

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestOrdinalAfterGrowsInOrderAndSlowly(t *testing.T) {
	last := ""
	for i := range 250000 {
		next := domain.OrdinalAfter(last)
		if next <= last {
			t.Fatalf("step %d: %q does not sort after %q", i, next, last)
		}
		last = next
	}
	if len(last) > 5 {
		t.Errorf("after 250000 tasks the ordinal is %q: it should grow with the logarithm", last)
	}
}

func TestOrdinalAfterCarriesAndLengthens(t *testing.T) {
	cases := map[string]string{
		"":    "aV",
		"aV":  "aW",
		"a9":  "aA",
		"az":  "b10",
		"bzz": "c100",
		"b1z": "b20",
		"aVx": "aW", // a fraction task.move added is dropped
		"Z":   "ZV", // not an ordinal of this scheme: still after it
	}
	for last, want := range cases {
		if got := domain.OrdinalAfter(last); got != want {
			t.Errorf("OrdinalAfter(%q) = %q, want %q", last, got, want)
		}
	}
}

// TestOrdinalAfterSortsAfterAnyString is a property over seeded random strings (domain tests
// use no rapid; decision W2-10): the result sorts after its input, whatever the input is.
func TestOrdinalAfterSortsAfterAnyString(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12)) //nolint:gosec // a seeded generator for a property test, not for secrets
	const alphabet = "0189AZaVyz{~ -"
	for range 20000 {
		var b strings.Builder
		for range r.IntN(8) {
			b.WriteByte(alphabet[r.IntN(len(alphabet))])
		}
		s := b.String()
		if got := domain.OrdinalAfter(s); got <= s {
			t.Fatalf("OrdinalAfter(%q) = %q does not sort after it", s, got)
		}
	}
}
