package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Store holds rows in maps. It is also its own unit of work: units run one at a time, and a
// unit whose function fails leaves the rows as they were before it began. The task number
// sequence is outside the rows, so a number is never handed out twice (as a database sequence).
type Store struct {
	unit sync.Mutex // one unit of work at a time
	mu   sync.Mutex // guards rows and number

	rows   rows
	number int64
}

// rows is everything a unit of work may roll back.
type rows struct {
	probes   map[uuid.UUID]domain.Probe
	files    map[uuid.UUID]domain.ProbeFile
	blobs    map[uuid.UUID][]byte
	tasks    map[uuid.UUID]domain.Task
	events   []domain.Event // in seq order: events[i].Seq is i+1
	keys     map[keyOf]ops.IdempotencyRecord
	settings map[string]json.RawMessage
}

type keyOf struct {
	actor uuid.UUID
	key   string
}

// clone copies the maps and the event list; the values in them are never changed in place.
func (r rows) clone() rows {
	return rows{
		probes: maps.Clone(r.probes), files: maps.Clone(r.files), blobs: maps.Clone(r.blobs),
		tasks: maps.Clone(r.tasks), events: slices.Clone(r.events), keys: maps.Clone(r.keys),
		settings: maps.Clone(r.settings),
	}
}

// New returns an empty store.
func New() *Store {
	return &Store{rows: rows{
		probes: map[uuid.UUID]domain.Probe{}, files: map[uuid.UUID]domain.ProbeFile{},
		blobs: map[uuid.UUID][]byte{}, tasks: map[uuid.UUID]domain.Task{},
		keys: map[keyOf]ops.IdempotencyRecord{}, settings: map[string]json.RawMessage{},
	}}
}

var (
	_ ops.ProbeStore       = (*Store)(nil)
	_ ops.ProbeFileStore   = (*Store)(nil)
	_ ops.Blobs            = (*Store)(nil)
	_ ops.UnitOfWork       = (*Store)(nil)
	_ ops.TaskStore        = (*Store)(nil)
	_ ops.EventStore       = (*Store)(nil)
	_ ops.IdempotencyStore = (*Store)(nil)
	_ ops.SettingStore     = (*Store)(nil)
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
	saved := s.rows.clone()
	s.mu.Unlock()
	restore := func() {
		s.mu.Lock()
		s.rows = saved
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
	if _, ok := s.rows.probes[p.ID]; ok {
		return fmt.Errorf("%w: probe %s", ErrDuplicate, p.ID)
	}
	s.rows.probes[p.ID] = clone(p)
	return nil
}

// Probe returns a copy of the row, or ops.ErrNotFound.
func (s *Store) Probe(_ context.Context, id uuid.UUID) (domain.Probe, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.rows.probes[id]
	if !ok {
		return domain.Probe{}, ops.ErrNotFound
	}
	return clone(p), nil
}

// InsertProbeFile stores a probe file row.
func (s *Store) InsertProbeFile(_ context.Context, f domain.ProbeFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows.files[f.ID]; ok {
		return fmt.Errorf("%w: probe file %s", ErrDuplicate, f.ID)
	}
	if _, ok := s.rows.probes[f.ProbeID]; !ok {
		return fmt.Errorf("memory: probe file %s names no probe %s", f.ID, f.ProbeID)
	}
	s.rows.files[f.ID] = f
	return nil
}

// ProbeFile returns a probe file row, or ops.ErrNotFound.
func (s *Store) ProbeFile(_ context.Context, id uuid.UUID) (domain.ProbeFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.rows.files[id]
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
	if _, ok := s.rows.blobs[id]; ok {
		return 0, fmt.Errorf("%w: blob %s", ErrDuplicate, id)
	}
	s.rows.blobs[id] = b
	return int64(len(b)), nil
}

// OpenBlob returns a reader over a copy of the bytes kept under id; nothing kept reads empty.
func (s *Store) OpenBlob(_ context.Context, id uuid.UUID) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return io.NopCloser(bytes.NewReader(bytes.Clone(s.rows.blobs[id]))), nil
}

// CountProbes returns the number of rows.
func (s *Store) CountProbes(context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.rows.probes), nil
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
