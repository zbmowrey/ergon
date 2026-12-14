package brief

import (
	"slices"
	"strings"
)

// escape writes a backslash before every line of text that is a label of 08#6 as a level-2
// heading, after any backslashes already there (B-4). A line that already reads as an escaped
// label gains one more, so that unescape gives every line back exactly (decision W3-01a).
func escape(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if escaped(l) {
			lines[i] = "\\" + l
		}
	}
	return strings.Join(lines, "\n")
}

// escaped says the line is a label as a level-2 heading, after zero or more backslashes.
func escaped(line string) bool {
	label, ok := strings.CutPrefix(strings.TrimLeft(line, "\\"), "## ")
	return ok && isLabel(label)
}

func isLabel(s string) bool {
	return slices.Contains(contractLabels(), s) || slices.Contains(laterLabels(), s)
}
