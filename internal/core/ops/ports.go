package ops

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The ports the core declares (docs/01-architecture.md section 6, rule PK-2). The composition
// root fills them; the core never reads the environment, the framework or the system clock.

// Clock answers "now". Every time the core writes or compares comes from it (rule PL-2).
type Clock interface {
	Now() time.Time
}

// IDs makes new row ids (UUIDv7 in production, a counting source in tests).
type IDs interface {
	New() uuid.UUID
}

// UnitOfWork runs fn atomically (SP-4): every store call made with the context fn receives
// joins one transaction, which commits when fn returns nil and rolls back otherwise. It may run
// fn again after a deadlock, so fn must have no effect outside the database (rule PL-3).
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// Signal tells listeners that something was committed (SP-6). The probe's signal names the
// action and the row; the real ones carry task_id, action, seq and task_version (RT-03).
type Signal struct {
	Action string
	ID     uuid.UUID
}

// Signals receives the signals of one committed unit of work, once, after the commit (PL-3).
// A lost signal is not a lost change (PL-4), so it returns nothing to act on.
type Signals interface {
	Committed(ctx context.Context, signals []Signal)
}

// ErrNotFound is what a store returns when no row matches.
var ErrNotFound = errors.New("store: no such row")

// ProbeStore stores the walking skeleton's probe rows (deleted in phase 2 with the probe).
type ProbeStore interface {
	InsertProbe(ctx context.Context, p domain.Probe) error
	Probe(ctx context.Context, id uuid.UUID) (domain.Probe, error)
	CountProbes(ctx context.Context) (int, error)
}
