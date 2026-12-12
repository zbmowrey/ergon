package ops

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// SignalProbeUploaded is the action of the signal an upload sends.
const SignalProbeUploaded = "probe.uploaded"

// sniffLen is how many first bytes the media sniffer sees (the standard library's detector
// reads at most 512).
const sniffLen = 512

// ErrBodyConsumed is returned when the unit of work runs an upload a second time (a deadlock
// retry, PL-3): the stream was read by the first run and cannot be read again. It is an
// internal error, so the client retries the whole call (04#10).
var ErrBodyConsumed = errors.New("ops: the upload's body was consumed by an earlier run of the unit of work")

// errFileTooLarge stops the blob store once a body passes the file limit.
var errFileTooLarge = errors.New("ops: the file is larger than its limit")

// ProbeUpload streams one file onto a probe row (01#8): the bytes are stored as they arrive,
// while their size and checksum are computed and their type detected from the first bytes;
// the row is written last, in the same unit of work, so an upload happens completely or not
// at all (OP-3). A body longer than the limit stops at the limit plus one byte and is refused.
func (c *Core) ProbeUpload(ctx context.Context, caller domain.Caller, in domain.ProbeUploadInput) (domain.ProbeFile, error) {
	consumed := false
	return write(ctx, c, caller, writeOp[domain.ProbeUploadInput, domain.ProbeFile]{
		op: OpProbeUpload, in: in, validate: domain.ValidateProbeUpload,
		keyless: true,
		body: func(ctx context.Context, in domain.ProbeUploadInput, now time.Time) (domain.ProbeFile, []effect, error) {
			if consumed {
				return domain.ProbeFile{}, nil, ErrBodyConsumed
			}
			consumed = true
			if _, err := c.ports.Probes.Probe(ctx, in.ProbeID); errors.Is(err, ErrNotFound) {
				return domain.ProbeFile{}, nil, &domain.RefusalError{Code: domain.CodeNotFound, Detail: "no probe " + in.ProbeID.String()}
			} else if err != nil {
				return domain.ProbeFile{}, nil, err
			}
			id := c.ports.IDs.New()
			body := &fileReader{r: in.Body, limit: domain.FileMax, sum: sha256.New()}
			n, err := c.ports.Blobs.PutBlob(ctx, id, body)
			if errors.Is(err, errFileTooLarge) {
				return domain.ProbeFile{}, nil, domain.LimitExceeded(domain.LimitFile, domain.FileMax,
					fmt.Sprintf("the file is larger than %d bytes", domain.FileMax))
			}
			if err != nil {
				return domain.ProbeFile{}, nil, err
			}
			if n != body.n {
				return domain.ProbeFile{}, nil, fmt.Errorf("ops: the blob store kept %d bytes of %d", n, body.n)
			}
			f := domain.ProbeFile{
				ID: id, ProbeID: in.ProbeID, Size: n, MediaType: c.ports.Media.Detect(body.head),
				CreatedAt: now,
			}
			copy(f.SHA256[:], body.sum.Sum(nil))
			if err := c.ports.ProbeFiles.InsertProbeFile(ctx, f); err != nil {
				return domain.ProbeFile{}, nil, err
			}
			return f, []effect{{probe: &Signal{Action: SignalProbeUploaded, TaskID: &f.ID}}}, nil
		},
	})
}

// ProbeDownload is a probe file and its bytes as a stream. The caller closes Body.
type ProbeDownload struct {
	File domain.ProbeFile
	Body io.ReadCloser
}

// ProbeDownload opens a probe file for reading. A missing file is the refusal not_found.
func (c *Core) ProbeDownload(ctx context.Context, caller domain.Caller, id uuid.UUID) (ProbeDownload, error) {
	return read(ctx, c, caller, OpProbeDownload, func(ctx context.Context) (ProbeDownload, error) {
		f, err := c.ports.ProbeFiles.ProbeFile(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return ProbeDownload{}, &domain.RefusalError{Code: domain.CodeNotFound, Detail: "no probe file " + id.String()}
		}
		if err != nil {
			return ProbeDownload{}, err
		}
		body, err := c.ports.Blobs.OpenBlob(ctx, f.ID)
		if err != nil {
			return ProbeDownload{}, err
		}
		return ProbeDownload{File: f, Body: body}, nil
	})
}

// fileReader counts, hashes and keeps the first bytes of what it passes on, and fails once
// more than limit bytes have passed.
type fileReader struct {
	r     io.Reader
	limit int64
	n     int64
	sum   hash.Hash
	head  []byte
}

func (f *fileReader) Read(p []byte) (int, error) {
	if f.n > f.limit {
		return 0, errFileTooLarge
	}
	// Never read past limit+1, so a body that lies about its length stops there.
	if room := f.limit + 1 - f.n; int64(len(p)) > room {
		p = p[:room]
	}
	n, err := f.r.Read(p)
	f.n += int64(n)
	f.sum.Write(p[:n]) // a hash never returns an error
	if len(f.head) < sniffLen {
		f.head = append(f.head, p[:min(n, sniffLen-len(f.head))]...)
	}
	if f.n > f.limit {
		return n, errFileTooLarge
	}
	return n, err
}
