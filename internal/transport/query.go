package transport

import (
	"maps"
	"slices"
	"strings"
)

// NULParam is the first query argument, by name, that holds a NUL character. No stored text has
// one, and PostgreSQL answers a filter that does with an error, so such a query is refused before
// the store.
func NULParam(q map[string][]string) (string, bool) {
	for _, name := range slices.Sorted(maps.Keys(q)) {
		if slices.ContainsFunc(q[name], func(v string) bool { return strings.ContainsRune(v, 0) }) {
			return name, true
		}
	}
	return "", false
}
