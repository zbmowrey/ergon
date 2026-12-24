package transport

import (
	"mime"
	"strconv"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// bareType is a media type without its parameters, in lower case.
func bareType(mediaType string) string {
	t, _, _ := strings.Cut(mediaType, ";")
	return strings.ToLower(strings.TrimSpace(t))
}

// TextFile says a file of mediaType is text as 05#10.2 reads it (domain.TextMediaType). MCP sends
// such a file as text, a slice at a time.
func TextFile(mediaType string) bool { return domain.TextMediaType(mediaType) }

// Inline says a browser may show a file of mediaType in place (04#9): a few image types, plain
// text and PDF. Every other type, SVG and HTML included, is sent as an attachment to save.
func Inline(mediaType string) bool {
	switch bareType(mediaType) {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "text/plain", "application/pdf":
		return true
	}
	return false
}

// FilePolicy is the content policy every stored file is sent with (04#9): a file comes from a
// worker, so the browser gives it an origin of its own and lets it run and load nothing. Inline
// style is what a browser's own page around an image or a text uses.
const FilePolicy = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

// FileHeaders are 04#9's for a stored file's bytes, on REST and on the dashboard: the detected
// type, the length, the checksum as the ETag (the bytes never change), no sniffing, FilePolicy, a
// long private cache, and inline only for the types Inline lists.
func FileHeaders(f domain.Attachment) map[string]string {
	disposition := "attachment"
	if Inline(*f.MediaType) {
		disposition = "inline"
	}
	named := mime.FormatMediaType(disposition, map[string]string{"filename": *f.FileName}) // never "": the type and parameter are fixed tokens; an unusual name is encoded (RFC 2231)
	return map[string]string{
		"Content-Type": *f.MediaType, "Content-Length": strconv.FormatInt(*f.SizeBytes, 10), "ETag": `"` + *f.SHA256 + `"`,
		"X-Content-Type-Options": "nosniff", "Content-Security-Policy": FilePolicy,
		"Cache-Control": "private, max-age=31536000, immutable", "Content-Disposition": named,
	}
}
