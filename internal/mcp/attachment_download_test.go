package mcp_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestAttachmentDownloadCarriesTextAndSmallFiles (05#10.2): text a slice at a time, never ending
// inside a character; other bytes as an embedded resource; a larger file refused naming REST; the
// file's resource is its bytes (05#11).
func TestAttachmentDownloadCarriesTextAndSmallFiles(t *testing.T) {
	cs, h, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "One"})
	id := func(res *sdk.CallToolResult) string {
		var out struct{ Attachment struct{ ID string } }
		remarshal(t, res.StructuredContent, &out)
		return out.Attachment.ID
	}
	text := id(call(t, cs, "attachment_upload", map[string]any{"task": "ERG-1", "file_name": "a.txt", "text": "héllo"}))
	var got struct {
		Offset, Length, TotalBytes int64
		Text                       string
	}
	remarshal(t, call(t, cs, "attachment_download", map[string]any{"attachment": text, "length": 2}).StructuredContent, &got)
	if got.Text != "h" || got.Length != 1 {
		t.Errorf("two bytes that cut a character: %+v", got)
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 40)...)
	image := id(call(t, cs, "attachment_upload", map[string]any{"task": "ERG-1", "file_name": "a.png", "content_base64": base64.StdEncoding.EncodeToString(png)}))
	res := call(t, cs, "attachment_download", map[string]any{"attachment": image})
	if blob, ok := res.Content[len(res.Content)-1].(*sdk.EmbeddedResource); !ok || !bytes.Equal(blob.Resource.Blob, png) || blob.Resource.MIMEType != "image/png" {
		t.Errorf("an image: %+v", res.Content)
	}
	big, err := h.UploadAttachment(context.Background(), domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI}, ops.AttachmentUpload{
		Task: "ERG-1", File: domain.FileInput{FileName: "big.bin", Size: -1}, Body: bytes.NewReader(make([]byte, domain.MCPBytesMax+1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	for what, args := range map[string]map[string]any{
		"over 1 MB":        {"attachment": big.Attachment.ID.String()},
		"past the end":     {"attachment": text, "offset": 99},
		"offset of a file": {"attachment": image, "offset": 1},
	} {
		if code := toolCode(t, call(t, cs, "attachment_download", args)); code != map[bool]string{true: "limit_exceeded", false: "validation_failed"}[what == "over 1 MB"] {
			t.Errorf("%s: %q", what, code)
		}
	}
	read, err := cs.ReadResource(context.Background(), &sdk.ReadResourceParams{URI: "ergon://attachments/" + text})
	if err != nil || read.Contents[0].Text != "héllo" {
		t.Errorf("the resource: %+v %v", read, err)
	}
}
