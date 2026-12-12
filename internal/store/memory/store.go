package memory

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"sync"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Store holds rows in maps. It is also its own unit of work: units run one at a time, and a
// unit whose function fails leaves the rows as they were before it began.
type Store struct {
	unit sync.Mutex // one unit of work at a time
	mu   sync.Mutex // guards the maps

	probes map[uuid.UUID]domain.Probe
	files  map[uuid.UUID]domain.ProbeFile
	blobs  map[uuid.UUID][]byte
}

// New returns an empty store.
func New() *Store {
	return &Store{
		probes: map[uuid.UUID]domain.Probe{},
		files:  map[uuid.UUID]domain.ProbeFile{},
		blobs:  map[uuid.UUID][]byte{},
	}
}

var (
	_ ops.ProbeStore     = (*Store)(nil)
	_ ops.ProbeFileStore = (*Store)(nil)
	_ ops.Blobs          = (*Store)(nil)
	_ ops.UnitOfWork     = (*Store)(nil)
)

type unitKey struct{}

// Do runs fn atomically: on an error or a panic every change fn made is undone.
func (s *Store) Do(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if ctx.Value(unitKey{}) == s {
		return fn(ctx)
	}
	s.unit.Lock()
	defer s.unit.Unlock()

	s.mu.Lock()
	savedProbes, savedFiles, savedBlobs := maps.Clone(s.probes), maps.Clone(s.files), maps.Clone(s.blobs)
	s.mu.Unlock()
	restore := func() {
		s.mu.Lock()
		s.probes, s.files, s.blobs = savedProbes, savedFiles, savedBlobs
		s.mu.Unlock()
	}
	defer func() {
		if p := recover(); p != nil {
			restore()
			panic(p)
		}
	}()
	if err := fn(context.WithValue(ctx, unitKey{}, s)); err != nil {
		restore()
		return err
	}
	return nil
}

// ErrDuplicate is returned for a second row with an id that exists.
var ErrDuplicate = errors.New("memory: duplicate key")

// InsertProbe stores a copy of p.
func (s *Store) InsertProbe(_ context.Context, p domain.Probe) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.probes[p.ID]; ok {
		return fmt.Errorf("%w: probe %s", ErrDuplicate, p.ID)
	}
	s.probes[p.ID] = clone(p)
	return nil
}

// Probe returns a copy of the row, or ops.ErrNotFound.
func (s *Store) Probe(_ context.Context, id uuid.UUID) (domain.Probe, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.probes[id]
	if !ok {
		return domain.Probe{}, ops.ErrNotFound
	}
	return clone(p), nil
}

// InsertProbeFile stores a probe file row.
func (s *Store) InsertProbeFile(_ context.Context, f domain.ProbeFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.files[f.ID]; ok {
		return fmt.Errorf("%w: probe file %s", ErrDuplicate, f.ID)
	}
	if _, ok := s.probes[f.ProbeID]; !ok {
		return fmt.Errorf("memory: probe file %s names no probe %s", f.ID, f.ProbeID)
	}
	s.files[f.ID] = f
	return nil
}

// ProbeFile returns a probe file row, or ops.ErrNotFound.
func (s *Store) ProbeFile(_ context.Context, id uuid.UUID) (domain.ProbeFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[id]
	if !ok {
		return domain.ProbeFile{}, ops.ErrNotFound
	}
	return f, nil
}

// PutBlob reads r to its end and keeps the bytes (the memory store is for tests; it does not
// stream). An error from r stores nothing.
func (s *Store) PutBlob(_ context.Context, id uuid.UUID, r io.Reader) (int64, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return int64(len(b)), err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.blobs[id]; ok {
		return 0, fmt.Errorf("%w: blob %s", ErrDuplicate, id)
	}
	s.blobs[id] = b
	return int64(len(b)), nil
}

// OpenBlob returns a reader over a copy of the bytes kept under id; nothing kept reads empty.
func (s *Store) OpenBlob(_ context.Context, id uuid.UUID) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return io.NopCloser(bytes.NewReader(bytes.Clone(s.blobs[id]))), nil
}

// CountProbes returns the number of rows.
func (s *Store) CountProbes(context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.probes), nil
}

func clone(p domain.Probe) domain.Probe {
	p.Tags = append([]string{}, p.Tags...)
	p.Payload = append([]byte(nil), p.Payload...)
	p.Bytes = append([]byte{}, p.Bytes...)
	if p.SeenAt != nil {
		seen := *p.SeenAt
		p.SeenAt = &seen
	}
	return p
}
