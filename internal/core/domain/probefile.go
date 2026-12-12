package domain

import (
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
)

// ProbeFile is the probe's streamed file (docs/11-roadmap.md section 4.2, "optionally with a
// streamed file"): the 25 MB file that goes in and out in risk check B3 (01#13). The row says
// what the bytes are; the bytes sit behind the blob port (01#8). Deleted with the probe in
// phase 2.
type ProbeFile struct {
	ID        uuid.UUID
	ProbeID   uuid.UUID
	Size      int64
	SHA256    [32]byte
	MediaType string
	CreatedAt time.Time
}

// FileMax is rule AT-1's limit on one file: 25 MB, in bytes of 10^6 (the docs write MiB where
// they mean 2^20).
const FileMax int64 = 25_000_000

// LimitFile names AT-1's limit in a limit_exceeded refusal.
const LimitFile = "file"

// ProbeUploadInput is what a caller gives probe.upload. Body is read once, as a stream.
type ProbeUploadInput struct {
	ProbeID uuid.UUID
	// Declared is the length the caller declared, or -1 when it declared none. A declared
	// length over the limit is refused before a byte is read (01#8).
	Declared int64
	Body     io.Reader
}

// ValidateProbeUpload checks an upload before anything is read.
func ValidateProbeUpload(in ProbeUploadInput) error {
	if in.Declared > FileMax {
		return LimitExceeded(LimitFile, FileMax,
			fmt.Sprintf("the file is %d bytes; at most %d are accepted", in.Declared, FileMax))
	}
	if in.Body == nil {
		return &RefusalError{
			Code: CodeValidationFailed, Detail: "the upload has no body",
			Fields: []FieldProblem{{Field: "body", Problem: "is required"}},
		}
	}
	return nil
}
