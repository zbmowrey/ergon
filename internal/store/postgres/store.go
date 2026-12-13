package postgres

import (
	"context"
	"database/sql"
	"time"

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

func (s *Store) q(ctx context.Context) *sqlcdb.Queries {
	return sqlcdb.New(s.handle(ctx))
}

func nullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}
