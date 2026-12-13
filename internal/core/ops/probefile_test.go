package ops_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TS-1 for the probe's streamed file (W1-08): the upload's pipeline order, its limit, its
// all-or-nothing rule, and the download.

func newProbe(t *testing.T, h harness.Core) domain.Probe {
	t.Helper()
	p, err := h.ProbeWrite(context.Background(), owner, input())
	if err != nil {
		t.Fatalf("ProbeWrite: %v", err)
	}
	return p
}

func upload(h harness.Core, p domain.Probe, body io.Reader, declared int64) (domain.ProbeFile, error) {
	return h.ProbeUpload(context.Background(), owner, domain.ProbeUploadInput{ProbeID: p.ID, Declared: declared, Body: body})
}

func download(t *testing.T, h harness.Core, f domain.ProbeFile) []byte {
	t.Helper()
	d, err := h.ProbeDownload(context.Background(), owner, f.ID)
	if err != nil {
		t.Fatalf("ProbeDownload: %v", err)
	}
	defer func() { _ = d.Body.Close() }()
	if d.File != f {
		t.Errorf("download's file %+v, uploaded %+v", d.File, f)
	}
	b, err := io.ReadAll(d.Body)
	if err != nil {
		t.Fatalf("reading the download: %v", err)
	}
	return b
}

func TestProbeUploadStoresTheBytesAndDescribesThem(t *testing.T) {
	h := harness.NewCore(t)
	p := newProbe(t, h)
	body := []byte("%PDF-1.7 a small document")

	f, err := upload(h, p, bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("ProbeUpload: %v", err)
	}
	want := domain.ProbeFile{
		ID: harness.CountingID(2), ProbeID: p.ID, Size: int64(len(body)), SHA256: sha256.Sum256(body),
		MediaType: "application/pdf", CreatedAt: harness.Epoch,
	}
	if f != want {
		t.Errorf("file: got %+v, want %+v", f, want)
	}
	if got := download(t, h, f); !bytes.Equal(got, body) {
		t.Errorf("downloaded %q, uploaded %q", got, body)
	}
	signals := h.Signals.Batches()
	if last := signals[len(signals)-1]; !reflect.DeepEqual(last, []ops.Signal{{Action: ops.SignalProbeUploaded, TaskID: &f.ID}}) {
		t.Errorf("the upload's signal: %v", last)
	}
}

func TestProbeUploadOfAnEmptyFile(t *testing.T) {
	h := harness.NewCore(t)
	f, err := upload(h, newProbe(t, h), strings.NewReader(""), 0)
	if err != nil {
		t.Fatalf("ProbeUpload: %v", err)
	}
	if f.Size != 0 || f.SHA256 != sha256.Sum256(nil) || f.MediaType != "application/octet-stream" {
		t.Errorf("empty file: %+v", f)
	}
	if got := download(t, h, f); len(got) != 0 {
		t.Errorf("downloaded %d bytes of an empty file", len(got))
	}
}

func TestProbeUploadAtTheLimitIsAccepted(t *testing.T) {
	h := harness.NewCore(t)
	f, err := upload(h, newProbe(t, h), io.LimitReader(zeros{}, domain.FileMax), -1)
	if err != nil {
		t.Fatalf("ProbeUpload of exactly %d bytes: %v", domain.FileMax, err)
	}
	if f.Size != domain.FileMax {
		t.Errorf("size %d, want %d", f.Size, domain.FileMax)
	}
}

func TestProbeUploadRefusesADeclaredLengthOverTheLimitBeforeReading(t *testing.T) {
	h := harness.NewCore(t)
	p := newProbe(t, h)
	before := len(h.Signals.Batches())
	body := &countingReader{}
	_, err := upload(h, p, body, domain.FileMax+1)
	r := limitRefusal(t, err)
	if r.Max != domain.FileMax {
		t.Errorf("max: got %d, want %d", r.Max, domain.FileMax)
	}
	if body.n != 0 {
		t.Errorf("%d bytes were read before the refusal", body.n)
	}
	if len(h.Signals.Batches()) != before {
		t.Error("a refused upload sent a signal")
	}
}

// A body longer than it declared (or than the limit, when it declared nothing) is stopped by
// counting at the limit plus one byte and refused, with nothing kept (01#8, OP-3).
func TestProbeUploadRefusesABodyThatRunsPastTheLimit(t *testing.T) {
	for _, declared := range []int64{-1, 10} {
		h := harness.NewCore(t)
		p := newProbe(t, h)
		before := len(h.Signals.Batches())
		body := &countingReader{}
		_, err := upload(h, p, body, declared)
		_ = limitRefusal(t, err)
		if body.n != domain.FileMax+1 {
			t.Errorf("declared %d: read %d bytes, want the limit plus one (%d)", declared, body.n, domain.FileMax+1)
		}
		if len(h.Signals.Batches()) != before {
			t.Errorf("declared %d: a refused upload sent a signal", declared)
		}
		if _, err := h.Store.ProbeFile(context.Background(), harness.CountingID(2)); !errors.Is(err, ops.ErrNotFound) {
			t.Errorf("declared %d: a refused upload kept its row: %v", declared, err)
		}
		if got := blob(t, h, harness.CountingID(2)); len(got) != 0 {
			t.Errorf("declared %d: a refused upload kept %d bytes", declared, len(got))
		}
	}
}

func TestProbeUploadOntoAMissingProbeIsNotFound(t *testing.T) {
	h := harness.NewCore(t)
	_, err := upload(h, domain.Probe{ID: harness.CountingID(99)}, strings.NewReader("x"), 1)
	refusal(t, err, domain.CodeNotFound)
}

func TestProbeUploadChecksTheCaller(t *testing.T) {
	h := harness.NewCore(t)
	_, err := h.ProbeUpload(context.Background(), domain.Caller{}, domain.ProbeUploadInput{Body: strings.NewReader("x")})
	refusal(t, err, domain.CodeForbidden)
}

func TestProbeUploadWithNoBodyIsInvalid(t *testing.T) {
	h := harness.NewCore(t)
	_, err := upload(h, newProbe(t, h), nil, -1)
	refusal(t, err, domain.CodeValidationFailed)
}

// The unit of work may run an operation twice (PL-3); a stream cannot be read twice, so the
// second run is an internal error and nothing is kept or signalled.
func TestProbeUploadRunTwiceByTheUnitIsAnInternalError(t *testing.T) {
	unit := &retryOnce{}
	h := harness.NewCore(t, func(p *ops.Ports) { unit.inner = p.Unit; p.Unit = unit })
	p := newProbe(t, h)
	before := len(h.Signals.Batches())
	_, err := upload(h, p, strings.NewReader("abc"), 3)
	if !errors.Is(err, ops.ErrBodyConsumed) {
		t.Fatalf("want ops.ErrBodyConsumed, got %v", err)
	}
	if _, ok := domain.RefusalOf(err); ok {
		t.Error("a consumed body became a refusal; it is an internal error, retried by the client")
	}
	if len(h.Signals.Batches()) != before {
		t.Error("a failed upload sent a signal")
	}
}

func TestProbeDownloadOfAMissingFileIsNotFound(t *testing.T) {
	h := harness.NewCore(t)
	_, err := h.ProbeDownload(context.Background(), owner, harness.CountingID(5))
	refusal(t, err, domain.CodeNotFound)
}

func TestProbeDownloadChecksTheCaller(t *testing.T) {
	h := harness.NewCore(t)
	_, err := h.ProbeDownload(context.Background(), domain.Caller{}, harness.CountingID(5))
	refusal(t, err, domain.CodeForbidden)
}

func limitRefusal(t *testing.T, err error) *domain.RefusalError {
	t.Helper()
	r, ok := domain.RefusalOf(err)
	if !ok || r.Code != domain.CodeLimitExceeded || r.Limit != domain.LimitFile {
		t.Fatalf("want refusal limit_exceeded on %q, got %v", domain.LimitFile, err)
	}
	return r
}

func blob(t *testing.T, h harness.Core, id [16]byte) []byte {
	t.Helper()
	r, err := h.Store.OpenBlob(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// zeros is an endless body of zero bytes.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// countingReader is an endless body that counts what is read from it.
type countingReader struct{ n int64 }

func (c *countingReader) Read(p []byte) (int, error) {
	clear(p)
	c.n += int64(len(p))
	return len(p), nil
}
