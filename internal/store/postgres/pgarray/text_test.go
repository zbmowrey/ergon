package pgarray_test

import (
	"reflect"
	"testing"

	"github.com/zbmowrey/ergon/internal/store/postgres/pgarray"
)

func roundTrip(t testing.TB, in pgarray.Text) pgarray.Text {
	t.Helper()
	v, err := in.Value()
	if err != nil {
		t.Fatalf("Value(%q): %v", in, err)
	}
	var out pgarray.Text
	if err := out.Scan(v); err != nil {
		t.Fatalf("Scan(%q): %v", v, err)
	}
	return out
}

func TestTextRoundTrips(t *testing.T) {
	for _, in := range []pgarray.Text{
		{},
		{"a"},
		{"a", "b c"},
		{"", "NULL", "null"},
		{"quote\"", "back\\slash", "{brace}", "comma,", " lead", "trail "},
		{"ünïcödé", "日本語", "emoji 🙂"},
	} {
		if got := roundTrip(t, in); !reflect.DeepEqual(got, in) {
			t.Errorf("round trip of %q gave %q", in, got)
		}
	}
}

func TestTextWritesNilAsEmpty(t *testing.T) {
	if got := roundTrip(t, nil); got == nil || len(got) != 0 {
		t.Fatalf("nil: want an empty, non-nil slice, got %#v", got)
	}
}

func TestTextReadsPostgresUnquotedForm(t *testing.T) {
	var got pgarray.Text
	if err := got.Scan([]byte(`{a,b,"c d"}`)); err != nil {
		t.Fatal(err)
	}
	if want := (pgarray.Text{"a", "b", "c d"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTextRefusesWhatItCannotHold(t *testing.T) {
	for _, src := range []any{nil, 42, "", "a", "{a,NULL}", "{{a},{b}}", "[1:1]={a}", "{a,}", "{\"a}", "{\"a\\}"} {
		var got pgarray.Text
		if err := got.Scan(src); err == nil {
			t.Errorf("Scan(%#v) = %q, want an error", src, got)
		}
	}
	if _, err := (pgarray.Text{"nul\x00"}).Value(); err == nil {
		t.Error("Value with a NUL byte: want an error")
	}
	if _, err := (pgarray.Text{"\x80"}).Value(); err == nil {
		t.Error("Value with invalid UTF-8: want an error")
	}
}

func FuzzTextRoundTrip(f *testing.F) {
	f.Add("a", "b c")
	f.Add("\"", "\\")
	f.Fuzz(func(t *testing.T, a, b string) {
		in := pgarray.Text{a, b}
		if _, err := in.Value(); err != nil {
			return // NUL bytes and invalid UTF-8 are refused, as text cannot store them
		}
		if got := roundTrip(t, in); !reflect.DeepEqual(got, in) {
			t.Fatalf("round trip of %q gave %q", in, got)
		}
	})
}
