package memory

import (
	"context"
	"errors"
	"fmt"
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
}

// New returns an empty store.
func New() *Store {
	return &Store{probes: map[uuid.UUID]domain.Probe{}}
}

var (
	_ ops.ProbeStore = (*Store)(nil)
	_ ops.UnitOfWork = (*Store)(nil)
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
	saved := maps.Clone(s.probes)
	s.mu.Unlock()
	restore := func() {
		s.mu.Lock()
		s.probes = saved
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
