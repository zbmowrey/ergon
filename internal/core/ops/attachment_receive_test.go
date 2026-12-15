package ops_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func incoming(task, name, body string) ops.AttachmentUpload {
	return ops.AttachmentUpload{Task: task, File: domain.FileInput{FileName: name, Size: int64(len(body))}, Body: strings.NewReader(body)}
}

// TestReceivingAFileLearnsItsSizeChecksumAndType: the bytes are streamed into a blob, and their
// size, SHA-256 and detected media type come back with the task (02#9); the task's file of the
// same checksum ends the unit (AT-2).
func TestReceivingAFileLearnsItsSizeChecksumAndType(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("a log line\n"))
	task, f, err := ops.ReceiveFile(ctx, h.Core, incoming("ERG-1", "run.log", "a log line\n"), false)
	if err != nil || task.Key != "ERG-1" || f.Size != 11 || f.SHA256 != hex.EncodeToString(sum[:]) || f.MediaType != "text/plain; charset=utf-8" {
		t.Fatalf("received %+v %+v %v", task, f, err)
	}
	held := domain.NewFile(task.ID, owner.ActorID, domain.FileInput{FileName: "run.log"}, f, h.Clock.Now())
	if err := h.Store.InsertAttachment(ctx, held); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ops.ReceiveFile(ctx, h.Core, incoming("ERG-1", "copy.log", "a log line\n"), false); err == nil || !strings.Contains(err.Error(), "holds this file") {
		t.Errorf("the same bytes again: %v, want the task's file", err)
	}
}

// TestReceivingAFileOverItsLimitsKeepsNothing: 25 MB and one byte (P-11 criterion 2), a body that
// ends before its declared length (criterion 4), bytes that are not the digest sent, an unknown
// task and a file past the instance's total are refused, and no bytes stay.
func TestReceivingAFileOverItsLimitsKeepsNothing(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	big := ops.AttachmentUpload{Task: "ERG-1", File: domain.FileInput{FileName: "big.bin", Size: -1}, Body: io.LimitReader(zeros{}, domain.FileMax+1)}
	cut := incoming("ERG-1", "cut.txt", "half")
	cut.File.Size = 8
	wrong := incoming("ERG-1", "a.txt", "abc")
	wrong.File.Digest = new(strings.Repeat("0", 64))
	for what, c := range map[string]struct {
		in   ops.AttachmentUpload
		code domain.Code
	}{
		"25 MB and one byte": {big, domain.CodeLimitExceeded},
		"a body cut short":   {cut, domain.CodeValidationFailed},
		"another digest":     {wrong, domain.CodeValidationFailed},
		"an unknown task":    {incoming("ERG-404", "a.txt", "abc"), domain.CodeNotFound},
	} {
		if _, _, err := ops.ReceiveFile(ctx, h.Core, c.in, false); !isCode(err, c.code) {
			t.Errorf("%s: %v, want %s", what, err, c.code)
		}
	}
	if _, err := h.SetSetting(ctx, owner, ops.SettingSetInput{Key: domain.LimitFilesTotal, Value: []byte("2")}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ops.ReceiveFile(ctx, h.Core, incoming("ERG-1", "a.txt", "abc"), false); !isCode(err, domain.CodeLimitExceeded) {
		t.Errorf("past the instance's total: %v", err)
	}
	broken := ops.AttachmentUpload{Task: "ERG-1", File: domain.FileInput{FileName: "a", Size: -1}, Body: io.MultiReader(strings.NewReader("ab"), errReader{})}
	if _, _, err := ops.ReceiveFile(ctx, h.Core, broken, false); !errors.Is(err, errBodyBroke) {
		t.Errorf("a body that broke: %v", err)
	}
}

// TestReceivingAFileTwiceOrWithABadSettingFails: a second run of the unit after the bytes were
// read, and a total setting that is no integer, end the upload with an error.
func TestReceivingAFileTwiceOrWithABadSettingFails(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ops.ReceiveFile(ctx, h.Core, incoming("ERG-1", "a.txt", "abc"), true); err == nil {
		t.Error("a second run after the bytes were read was taken")
	}
	if err := h.Store.PutSetting(ctx, domain.LimitFilesTotal, []byte(`"lots"`), h.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ops.ReceiveFile(ctx, h.Core, incoming("ERG-1", "a.txt", "abc"), false); err == nil {
		t.Error("a total that is no integer was taken")
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

var errBodyBroke = errors.New("the body broke")

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errBodyBroke }
