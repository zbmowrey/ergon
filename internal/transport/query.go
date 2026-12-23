package transport

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// Unstorable reports whether s holds a NUL character or bytes that are not UTF-8. No stored text
// has either, and PostgreSQL answers a statement that carries one with an error.
func Unstorable(s string) bool {
	return !utf8.ValidString(s) || strings.ContainsRune(s, 0)
}

// UnstorableParam is the first query argument, by name, whose name or value is unstorable text, so
// that such a query is refused before the store or a page that repeats the name.
func UnstorableParam(q map[string][]string) (string, bool) {
	for _, name := range slices.Sorted(maps.Keys(q)) {
		if Unstorable(name) || slices.ContainsFunc(q[name], Unstorable) {
			return name, true
		}
	}
	return "", false
}
