package postgres_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// E3.5 (01#13, B3's file half; W3-05): a 25 MB file goes in and out through the core on the
// PostgreSQL store, as REST streams it (the adapters only copy), while the heap stays flat; 25 MB
// and one byte is refused naming the limit, and nothing of it stays. REST's own refusal of it from
// Content-Length is P11_AC2's.

// flatBudget is how far the heap may rise during one transfer: a third of the file. Streaming
// holds a few 256 KiB chunks and their copies; buffering would hold the whole file, which the
// control shows the sampler sees.
const flatBudget = 8 << 20

func TestE3_5_A25MBFileGoesInAndOutWithFlatMemory(t *testing.T) {
	held := []byte{}
	if base, peak := peakHeap(func() { held = bytes.Repeat([]byte{1}, int(domain.FileMax)) }); peak-base < uint64(domain.FileMax)*9/10 {
		t.Fatalf("the sampler missed a %d-byte buffer (rise %d), so it cannot show memory is flat", domain.FileMax, peak-base)
	}
	held = nil
	_ = held
	ctx, core := context.Background(), newCore(t, scratchSchema(t))
	caller := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.CreateTask(ctx, caller, ops.TaskInput{Fields: domain.Input{"title": "E3.5"}}); err != nil {
		t.Fatal(err)
	}
	sent, got := sha256.New(), sha256.New()
	var up ops.AttachmentUploaded
	var err error
	upBase, upPeak := peakHeap(func() {
		up, err = core.UploadAttachment(ctx, caller, ops.AttachmentUpload{
			Task: "ERG-1", File: domain.FileInput{FileName: "big.bin", Size: domain.FileMax}, Body: io.TeeReader(io.LimitReader(zeros{}, domain.FileMax), sent),
		})
	})
	if err != nil || *up.Attachment.SHA256 != hex.EncodeToString(sent.Sum(nil)) {
		t.Fatalf("upload: %v %+v", err, up.Attachment)
	}
	downBase, downPeak := peakHeap(func() {
		var content ops.AttachmentContent
		if content, err = core.DownloadAttachment(ctx, caller, up.Attachment.ID.String()); err == nil {
			_, err = io.Copy(got, content.Body)
			_ = content.Body.Close()
		}
	})
	if err != nil || hex.EncodeToString(got.Sum(nil)) != *up.Attachment.SHA256 {
		t.Fatalf("download: %v, or another checksum", err)
	}
	t.Logf("E3.5: upload heap +%d KiB, download +%d KiB, file %d bytes", (upPeak-upBase)>>10, (downPeak-downBase)>>10, domain.FileMax)
	if upPeak-upBase > flatBudget || downPeak-downBase > flatBudget {
		t.Errorf("memory did not stay flat: rise of %d and %d bytes, budget %d", upPeak-upBase, downPeak-downBase, flatBudget)
	}
	_, err = core.UploadAttachment(ctx, caller, ops.AttachmentUpload{Task: "ERG-1", File: domain.FileInput{FileName: "over.bin", Size: -1}, Body: io.LimitReader(zeros{}, domain.FileMax+1)})
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeLimitExceeded || r.Limit != domain.LimitFile {
		t.Errorf("25 MB and one byte: %v", err)
	}
	if bytesHeld, _ := core.ListAttachments(ctx, caller, ops.AttachmentList{Task: "ERG-1"}); len(bytesHeld.Attachments) != 1 {
		t.Errorf("the refused file stayed: %+v", bytesHeld.Attachments)
	}
}

// peakHeap runs fn and returns the heap before it and its highest point while fn ran, sampled
// every millisecond, with the collector at GOGC=10 so the peak is close to what is live.
func peakHeap(fn func()) (base, peak uint64) {
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	runtime.GC()
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	read := func() uint64 {
		metrics.Read(sample)
		return sample[0].Value.Uint64()
	}
	base = read()
	var mu sync.Mutex
	peak = base
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				mu.Lock()
				peak = max(peak, read())
				mu.Unlock()
			}
		}
	})
	fn()
	close(stop)
	wg.Wait()
	return base, max(peak, read())
}

// zeros reads as an endless run of zero bytes.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
