package mcp

import (
	"encoding/base64"
	"io"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TestDecodeUploadCarriesSmallFilesOnly: text or base64, exactly one, within 256 KB and 1 MB; a
// larger file is refused naming REST's upload (05#10.1, MCP-14).
func TestDecodeUploadCarriesSmallFilesOnly(t *testing.T) {
	in, err := decodeUpload(map[string]any{"task": "ERG-1", "file_name": "a.bin", "content_base64": base64.StdEncoding.EncodeToString([]byte("hello")), "role": "evidence"})
	if body, _ := io.ReadAll(in.Body); err != nil || string(body) != "hello" || in.File.Size != 5 || *in.File.Role != "evidence" {
		t.Fatalf("base64: %+v %v", in, err)
	}
	for what, c := range map[string]struct {
		args map[string]any
		code domain.Code
	}{
		"both":           {map[string]any{"file_name": "a", "text": "a", "content_base64": "YQ=="}, domain.CodeValidationFailed},
		"neither":        {map[string]any{"file_name": "a"}, domain.CodeValidationFailed},
		"no base64":      {map[string]any{"file_name": "a", "content_base64": "!!"}, domain.CodeValidationFailed},
		"a number":       {map[string]any{"file_name": 5, "text": "a"}, domain.CodeValidationFailed},
		"too much text":  {map[string]any{"file_name": "a", "text": strings.Repeat("a", domain.MCPTextMax+1)}, domain.CodeLimitExceeded},
		"too many bytes": {map[string]any{"file_name": "a", "content_base64": base64.StdEncoding.EncodeToString(make([]byte, domain.MCPBytesMax+1))}, domain.CodeLimitExceeded},
	} {
		if _, err := decodeUpload(c.args); func() bool { r, ok := domain.RefusalOf(err); return !ok || r.Code != c.code }() {
			t.Errorf("%s: %v, want %s", what, err, c.code)
		}
	}
}
