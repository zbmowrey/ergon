package mcp_test

import (
	"encoding/base64"
	"strings"
	"testing"
)

// TestAttachmentUploadTakesBase64AndRefusesALargeFile: a small file in base64 is stored; a larger
// text is refused naming REST's upload (05#10.1).
func TestAttachmentUploadTakesBase64AndRefusesALargeFile(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "One"})
	if res := call(t, cs, "attachment_upload", map[string]any{"task": "ERG-1", "file_name": "a.bin", "content_base64": base64.StdEncoding.EncodeToString([]byte("hello"))}); res.IsError {
		t.Fatalf("base64: %v", res.Content)
	}
	if code := toolCode(t, call(t, cs, "attachment_upload", map[string]any{"task": "ERG-1", "file_name": "a", "text": strings.Repeat("a", 256<<10+1)})); code != "limit_exceeded" {
		t.Errorf("too much text: %q", code)
	}
}
