package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// ChunkSize is how many bytes one chunk row holds (01#8: up to 256 KiB, provisional). Memory
// per transfer is about one chunk and what the driver copies of it, whatever the file's size.
const ChunkSize = 256 << 10

var _ ops.Blobs = (*Store)(nil)

// PutBlob writes r as chunk rows of ChunkSize bytes, one row as each fills, reusing one
// buffer. The rows join the transaction of ctx, so a failed unit leaves none.
func (s *Store) PutBlob(ctx context.Context, id uuid.UUID, r io.Reader) (int64, error) {
	buf := make([]byte, ChunkSize)
	var total int64
	for n := int64(0); ; n++ {
		got, err := io.ReadFull(r, buf)
		if got > 0 {
			if ierr := s.q(ctx).InsertAttachmentChunk(ctx, sqlcdb.InsertAttachmentChunkParams{AttachmentID: id, N: n, Data: buf[:got]}); ierr != nil {
				return total, ierr
			}
			total += int64(got)
		}
		switch {
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return total, nil
		case err != nil:
			return total, fmt.Errorf("postgres: reading blob %s: %w", id, err)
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
	next int64
	buf  []byte
	err  error
}

func (b *blobReader) Read(p []byte) (int, error) {
	for len(b.buf) == 0 {
		if b.err != nil {
			return 0, b.err
		}
		data, err := b.s.q(b.ctx).GetAttachmentChunk(b.ctx, sqlcdb.GetAttachmentChunkParams{AttachmentID: b.id, N: b.next})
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
