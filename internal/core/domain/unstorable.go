package domain

import (
	"bytes"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Unstorable reports whether s holds a NUL character or bytes that are not UTF-8. No stored text
// has either, and PostgreSQL answers a statement that carries one with an error.
func Unstorable(s string) bool {
	return !utf8.ValidString(s) || strings.ContainsRune(s, 0)
}

// UnstorableJSON reports whether a valid JSON text writes a string no store can hold: bytes that
// are not UTF-8, an escaped NUL or half of a surrogate pair. It reads the text as written, as
// PostgreSQL does: decoding keeps only the last of two members with one name.
func UnstorableJSON(b []byte) bool {
	nul, lone := escapes(b)
	return nul || lone || !utf8.Valid(b)
}

// ChangedByDecoding reports whether a valid JSON text writes a string that decoding changes without
// a word, to U+FFFD: half of a surrogate pair, or bytes that are not UTF-8 (ERG-1784).
func ChangedByDecoding(b []byte) bool {
	_, lone := escapes(b)
	return lone || !utf8.Valid(b)
}

// escapes reports whether a valid JSON text escapes a NUL, or half of a surrogate pair.
func escapes(b []byte) (nul, lone bool) {
	// Valid JSON has a backslash only inside a string, always followed by what it escapes.
	for i := 0; i < len(b)-1; i++ {
		if b[i] != '\\' {
			continue
		}
		r, ok := escapedUnit(b[i:])
		switch {
		case !ok:
			i++ // another escape: skip what it escapes, which may be a backslash
		case r == 0:
			nul = true
			i += 5
		case utf16.IsSurrogate(r):
			if low, ok := escapedUnit(b[i+6:]); ok && utf16.DecodeRune(r, low) != utf8.RuneError {
				i += 11
			} else {
				lone = true
				i += 5
			}
		default:
			i += 5
		}
	}
	return nul, lone
}

// UnstorableMember names the first member, by name, of a JSON object whose value bad reports, ""
// when there is none or b is no object.
func UnstorableMember(b []byte, bad func([]byte) bool) string {
	var members map[string]json.RawMessage
	if json.Unmarshal(b, &members) != nil {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(members)) {
		if bad(members[name]) {
			return name
		}
	}
	return ""
}

// What PostgreSQL's numeric, and so jsonb, holds: digits before the point, digits after it, and the
// largest exponent it reads at all.
const (
	numberWholeMax    = 131072
	numberFractionMax = 16383
	numberExponentMax = math.MaxInt32 / 2
)

// unstorableNumber reports whether a valid JSON text writes a number past those limits, the ones
// behind a second member of one name included. It counts digits and computes no value, so a huge
// exponent costs nothing.
func unstorableNumber(b []byte) bool {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	for {
		token, err := d.Token()
		if err != nil {
			return false
		}
		if n, ok := token.(json.Number); ok && !storableNumber(string(n)) {
			return true
		}
	}
}

func storableNumber(s string) bool {
	mantissa, exponent := strings.TrimPrefix(s, "-"), 0
	if i := strings.IndexAny(mantissa, "eE"); i >= 0 {
		e, err := strconv.Atoi(mantissa[i+1:])
		if err != nil || e > numberExponentMax || e < -numberExponentMax {
			return false
		}
		mantissa, exponent = mantissa[:i], e
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	if len(fraction)-exponent > numberFractionMax { // as written: PostgreSQL keeps the zeros, so 0 too
		return false
	}
	digits := whole + fraction
	zeros := len(digits) - len(strings.TrimLeft(digits, "0"))
	return zeros == len(digits) || len(whole)-zeros+exponent <= numberWholeMax
}

// escapedUnit reads the UTF-16 unit of an escape written with four hex digits at the start of b.
func escapedUnit(b []byte) (rune, bool) {
	if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
		return 0, false
	}
	n, err := strconv.ParseUint(string(b[2:6]), 16, 16)
	return rune(n), err == nil
}
