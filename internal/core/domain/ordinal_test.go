package domain_test

import (
	"errors"
	"math/rand/v2"
	"slices"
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

func TestOrdinalBetweenCases(t *testing.T) {
	cases := []struct{ lo, hi, want string }{
		{"", "", "aV"},
		{"aV", "", "aW"},
		{"aV", "aX", "aW"},
		{"aV", "aW", "aVV"},
		{"", "aV", "I"},
		{"", "1", "0V"},
		{"", "01", "00V"},
		{"az", "b10", "azV"},
		{"aVz", "aW", "aVzV"},
		{"aV", "aV1", "aV0V"},
	}
	for _, c := range cases {
		if got, err := domain.OrdinalBetween(c.lo, c.hi); err != nil || got != c.want {
			t.Errorf("OrdinalBetween(%q, %q) = %q, %v; want %q", c.lo, c.hi, got, err, c.want)
		}
	}
	for _, c := range [][2]string{{"aW", "aV"}, {"aV", "aV"}, {"a", "a0"}, {"a~", "b"}, {"a", "a~"}} {
		if got, err := domain.OrdinalBetween(c[0], c[1]); !errors.Is(err, domain.ErrNoOrdinal) {
			t.Errorf("OrdinalBetween(%q, %q) = %q, %v; want ErrNoOrdinal", c[0], c[1], got, err)
		}
	}
}

// TestOrdinalBetweenAlwaysFindsRoom is a property over seeded random moves into one band: each
// new ordinal goes between two neighbours (or past an end) of the band as it stands, sorts
// strictly between them, and leaves room on both sides, however often one gap is split.
func TestOrdinalBetweenAlwaysFindsRoom(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 14)) //nolint:gosec // a seeded generator for a property test, not for secrets
	band := []string{domain.OrdinalAfter("")}
	for step := range 5000 {
		i := r.IntN(len(band) + 1) // the new one goes before band[i]; len(band) is the end
		if r.IntN(3) == 0 {        // runs of moves into the gap after the first task
			i = min(1, len(band))
		}
		lo, hi := "", ""
		if i > 0 {
			lo = band[i-1]
		}
		if i < len(band) {
			hi = band[i]
		}
		got, err := domain.OrdinalBetween(lo, hi)
		if err != nil || got <= lo || (hi != "" && got >= hi) {
			t.Fatalf("step %d: OrdinalBetween(%q, %q) = %q, %v", step, lo, hi, got, err)
		}
		band = slices.Insert(band, i, got)
	}
	if !slices.IsSorted(band) {
		t.Fatal("the band is out of order")
	}
	for i := range len(band) - 1 {
		if _, err := domain.OrdinalBetween(band[i], band[i+1]); err != nil {
			t.Fatalf("no room between %q and %q", band[i], band[i+1])
		}
	}
}

// TestOrdinalBetweenOneGapGrowsSlowly splits the gap right after the first task 200 times: each
// split adds at most one digit to the ordinal every few moves, not one a move.
func TestOrdinalBetweenOneGapGrowsSlowly(t *testing.T) {
	lo, hi := domain.OrdinalAfter(""), domain.OrdinalAfter(domain.OrdinalAfter(""))
	for range 200 {
		got, err := domain.OrdinalBetween(lo, hi)
		if err != nil {
			t.Fatal(err)
		}
		hi = got
	}
	if len(hi) > 60 {
		t.Errorf("after 200 moves into one gap the ordinal is %d bytes: %q", len(hi), hi)
	}
}
