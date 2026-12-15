package transport_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/transport"
)

// TestFileTypes: which files MCP carries as text (05#10.2) and which a browser may show in place (04#9).
func TestFileTypes(t *testing.T) {
	for _, c := range []struct {
		mediaType    string
		text, inline bool
	}{
		{"text/plain; charset=utf-8", true, true},
		{"text/html; charset=utf-8", true, false},
		{"Application/JSON", true, false},
		{"text/markdown", true, false},
		{"image/svg+xml", false, false},
		{"image/png", false, true},
		{"application/pdf", false, true},
		{"application/octet-stream", false, false},
	} {
		if transport.TextFile(c.mediaType) != c.text || transport.Inline(c.mediaType) != c.inline {
			t.Errorf("%s: text %v, inline %v; want %v, %v", c.mediaType, transport.TextFile(c.mediaType), transport.Inline(c.mediaType), c.text, c.inline)
		}
	}
}
