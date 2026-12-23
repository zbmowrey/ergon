package domain

import (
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
// PostgreSQL does: decoding keeps only the last of two members with one name, and changes a lone
// surrogate to U+FFFD.
func UnstorableJSON(b []byte) bool {
	if !utf8.Valid(b) {
		return true
	}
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
			return true
		case utf16.IsSurrogate(r):
			low, ok := escapedUnit(b[i+6:])
			if !ok || utf16.DecodeRune(r, low) == utf8.RuneError {
				return true
			}
			i += 11
		default:
			i += 5
		}
	}
	return false
}

// escapedUnit reads the UTF-16 unit of an escape written with four hex digits at the start of b.
func escapedUnit(b []byte) (rune, bool) {
	if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
		return 0, false
	}
	n, err := strconv.ParseUint(string(b[2:6]), 16, 16)
	return rune(n), err == nil
}
