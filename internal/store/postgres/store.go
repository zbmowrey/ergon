package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/pgarray"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// DBTX is the four methods of database/sql the store uses (SP-3). The framework's handle, a
// *sql.DB and a *sql.Tx all have them.
type DBTX = sqlcdb.DBTX

// Handle returns the handle for a context: the open transaction, or the pool.
type Handle func(ctx context.Context) DBTX

// Store implements the core's storage ports over PostgreSQL.
type Store struct {
	handle Handle
}

// New returns a store that runs every query on handle(ctx).
func New(handle Handle) *Store {
	return &Store{handle: handle}
}

var _ ops.ProbeStore = (*Store)(nil)

func (s *Store) q(ctx context.Context) *sqlcdb.Queries {
	return sqlcdb.New(s.handle(ctx))
}

// InsertProbe stores one probe row.
func (s *Store) InsertProbe(ctx context.Context, p domain.Probe) error {
	return s.q(ctx).InsertProbe(ctx, sqlcdb.InsertProbeParams{
		ID:        p.ID,
		Label:     p.Label,
		Tags:      pgarray.Text(p.Tags),
		Payload:   p.Payload,
		Bytes:     nonNil(p.Bytes),
		CreatedAt: p.CreatedAt,
		SeenAt:    nullTime(p.SeenAt),
	})
}

// CountProbes returns the number of probe rows.
func (s *Store) CountProbes(ctx context.Context) (int, error) {
	n, err := s.q(ctx).CountProbes(ctx)
	return int(n), err
}

// Probe reads one probe row, or returns ops.ErrNotFound.
func (s *Store) Probe(ctx context.Context, id uuid.UUID) (domain.Probe, error) {
	row, err := s.q(ctx).GetProbe(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Probe{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Probe{}, err
	}
	p := domain.Probe{
		ID:        row.ID,
		Label:     row.Label,
		Tags:      []string(row.Tags),
		Payload:   row.Payload,
		Bytes:     nonNil(row.Bytes),
		CreatedAt: row.CreatedAt.UTC(),
	}
	if row.SeenAt.Valid {
		seen := row.SeenAt.Time.UTC()
		p.SeenAt = &seen
	}
	return p, nil
}

func nonNil(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

func nullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}
