package pgarray_test

import (
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/store/postgres/pgarray"
)

// element draws any text element PostgreSQL can hold: valid UTF-8 without a NUL byte, with the
// characters the array literal must escape (quote, backslash, braces, comma, space) made likely.
func element() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.String(),
		rapid.StringMatching(`[a-z"\\{}, ]{0,8}`),
		rapid.SampledFrom([]string{"", "NULL", "null", " ", "\"", "\\"}),
	).Filter(func(s string) bool { return !strings.ContainsRune(s, 0) })
}

// T4 (03#6): every array of text elements comes back from Value and Scan as it went in.
func TestTextRoundTripsAnyArray(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		in := pgarray.Text(rapid.SliceOf(element()).Draw(rt, "in"))
		v, err := in.Value()
		if err != nil {
			rt.Fatalf("Value(%q): %v", in, err)
		}
		var out pgarray.Text
		if err := out.Scan(v); err != nil {
			rt.Fatalf("Scan(%q): %v", v, err)
		}
		if len(in) == 0 {
			in = pgarray.Text{}
		}
		if !reflect.DeepEqual(out, in) {
			rt.Fatalf("round trip of %q gave %q", in, out)
		}
	})
}

// T4 (03#6): an array with a NUL byte in any element is refused, never written.
func TestTextRefusesANulByteAnywhere(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		in := pgarray.Text(rapid.SliceOfN(element(), 1, 8).Draw(rt, "in"))
		i := rapid.IntRange(0, len(in)-1).Draw(rt, "i")
		at := rapid.IntRange(0, len(in[i])).Draw(rt, "at")
		in[i] = in[i][:at] + "\x00" + in[i][at:]
		if _, err := in.Value(); err == nil {
			rt.Fatalf("Value(%q): want an error for the NUL byte in element %d", in, i)
		}
	})
}
