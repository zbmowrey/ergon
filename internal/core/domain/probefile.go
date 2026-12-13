package domain

import (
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
