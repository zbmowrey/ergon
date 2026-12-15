package transport

import "strings"

// bareType is a media type without its parameters, in lower case.
func bareType(mediaType string) string {
	t, _, _ := strings.Cut(mediaType, ";")
	return strings.ToLower(strings.TrimSpace(t))
}

// TextFile says a file of mediaType is text as 05#10.2 reads it: a text/* type, JSON, YAML or
// Markdown. MCP sends such a file as text, a slice at a time.
func TextFile(mediaType string) bool {
	t := bareType(mediaType)
	switch t {
	case "application/json", "application/yaml", "application/x-yaml", "text/markdown":
		return true
	}
	return strings.HasPrefix(t, "text/")
}

// Inline says a browser may show a file of mediaType in place (04#9): a few image types, plain
// text and PDF. Every other type, SVG and HTML included, is sent as an attachment to save.
func Inline(mediaType string) bool {
	switch bareType(mediaType) {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "text/plain", "application/pdf":
		return true
	}
	return false
}
