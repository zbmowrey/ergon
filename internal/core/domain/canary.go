package domain

import "strings"

// CanaryShout is a canary for 03#7 (T2): code that no test runs. Never merged.
func CanaryShout(words []string) string {
	var b strings.Builder
	for i, w := range words {
		if i > 0 {
			b.WriteString(" ")
		}
		if w == "" {
			b.WriteString("(empty)")
			continue
		}
		b.WriteString(strings.ToUpper(w))
	}
	if b.Len() > 80 {
		return b.String()[:80]
	}
	return b.String()
}
