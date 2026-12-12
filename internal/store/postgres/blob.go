package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// ChunkSize is how many bytes one chunk row holds (01#8: up to 256 KiB, provisional). Memory
// per transfer is about one chunk and what the driver copies of it, whatever the file's size.
const ChunkSize = 256 << 10

var (
	_ ops.ProbeFileStore = (*Store)(nil)
	_ ops.Blobs          = (*Store)(nil)
)

// InsertProbeFile stores one probe file row.
func (s *Store) InsertProbeFile(ctx context.Context, f domain.ProbeFile) error {
	return s.q(ctx).InsertProbeFile(ctx, sqlcdb.InsertProbeFileParams{
		ID: f.ID, ProbeID: f.ProbeID, Size: f.Size, Sha256: f.SHA256[:], MediaType: f.MediaType,
		CreatedAt: f.CreatedAt,
	})
}

// ProbeFile reads one probe file row, or returns ops.ErrNotFound.
func (s *Store) ProbeFile(ctx context.Context, id uuid.UUID) (domain.ProbeFile, error) {
	row, err := s.q(ctx).GetProbeFile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ProbeFile{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.ProbeFile{}, err
	}
	f := domain.ProbeFile{
		ID: row.ID, ProbeID: row.ProbeID, Size: row.Size, MediaType: row.MediaType,
		CreatedAt: row.CreatedAt.UTC(),
	}
	if len(row.Sha256) != len(f.SHA256) {
		return domain.ProbeFile{}, fmt.Errorf("postgres: probe file %s has a checksum of %d bytes", id, len(row.Sha256))
	}
	copy(f.SHA256[:], row.Sha256)
	return f, nil
}

// PutBlob writes r as chunk rows of ChunkSize bytes, one row as each fills, reusing one
// buffer. The rows join the transaction of ctx, so a failed unit leaves none.
func (s *Store) PutBlob(ctx context.Context, id uuid.UUID, r io.Reader) (int64, error) {
	buf := make([]byte, ChunkSize)
	var total int64
	for n := int32(0); ; n++ {
		got, err := io.ReadFull(r, buf)
		if got > 0 {
			if ierr := s.q(ctx).InsertProbeChunk(ctx, sqlcdb.InsertProbeChunkParams{BlobID: id, N: n, Data: buf[:got]}); ierr != nil {
				return total, ierr
			}
			total += int64(got)
		}
		switch {
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return total, nil
		case err != nil:
			return total, fmt.Errorf("postgres: reading blob %s: %w", id, err)
		case n == math.MaxInt32:
			return total, fmt.Errorf("postgres: blob %s has too many chunks", id)
		}
	}
}

// OpenBlob returns a reader that fetches one chunk at a time, in order, on ctx.
func (s *Store) OpenBlob(ctx context.Context, id uuid.UUID) (io.ReadCloser, error) {
	return &blobReader{ctx: ctx, s: s, id: id}, nil
}

type blobReader struct {
	ctx  context.Context
	s    *Store
	id   uuid.UUID
	next int32
	buf  []byte
	err  error
}

func (b *blobReader) Read(p []byte) (int, error) {
	for len(b.buf) == 0 {
		if b.err != nil {
			return 0, b.err
		}
		data, err := b.s.q(b.ctx).GetProbeChunk(b.ctx, sqlcdb.GetProbeChunkParams{BlobID: b.id, N: b.next})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			b.err = io.EOF
		case err != nil:
			b.err = fmt.Errorf("postgres: reading chunk %d of blob %s: %w", b.next, b.id, err)
		default:
			b.buf = data
			b.next++
		}
	}
	n := copy(p, b.buf)
	b.buf = b.buf[n:]
	return n, nil
}

func (b *blobReader) Close() error {
	b.buf, b.err = nil, io.ErrClosedPipe
	return nil
}
