package memory

import (
	"context"
	"encoding/json"
	"errors"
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
		tasks: maps.Clone(r.tasks), events: slices.Clone(r.events), keys: maps.Clone(r.keys),
		settings: maps.Clone(r.settings),
	}
}

// New returns an empty store.
func New() *Store {
	return &Store{rows: rows{
		tasks: map[uuid.UUID]domain.Task{},
		keys:  map[keyOf]ops.IdempotencyRecord{}, settings: map[string]json.RawMessage{},
	}}
}

var (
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
