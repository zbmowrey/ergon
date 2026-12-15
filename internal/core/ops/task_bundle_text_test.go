package ops_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestTheBundleShowsAShortTextFilesText (C-06, W3-04a's debt): a context text file of at most 32 KB
// comes with its text; a longer one, a file that is not text, and one that is not UTF-8 do not.
func TestTheBundleShowsAShortTextFilesText(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	agent := domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceMCP}
	k := file(t, h, agent, 1)
	for name, body := range map[string][]byte{
		"short.txt": []byte("a short log"), "long.txt": bytes.Repeat([]byte("a"), domain.BundleTextMax+1),
		"image.png": append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20)...), "latin.txt": []byte("not utf-8: \xff\xfe"),
	} {
		if _, err := h.UploadAttachment(ctx, agent, ops.AttachmentUpload{Task: k[0], File: domain.FileInput{FileName: name, Size: -1}, Body: bytes.NewReader(body)}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := h.ReadBundle(ctx, agent, ops.TaskBundle{Task: k[0], MaxBytes: ops.BundleBudgetMCPMax})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range got.Bundle.Attachments {
		if want := *a.Attachment.FileName == "short.txt"; (a.Text != nil) != want || (want && *a.Text != "a short log") {
			t.Errorf("%s: text %v", *a.Attachment.FileName, a.Text != nil)
		}
	}
	if len(got.Bundle.Attachments) != 4 {
		t.Errorf("attachments: %d", len(got.Bundle.Attachments))
	}
}
