package postgres

import (
	"context"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/pgarray"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.LaneStore = (*Store)(nil)

// Lanes reads every lane, by position and then key.
func (s *Store) Lanes(ctx context.Context) ([]domain.Lane, error) {
	rows, err := s.q(ctx).ListLanes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Lane, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.Lane{
			ID: r.ID, Key: r.Key, Name: r.Name, Description: pstr[string](r.Description),
			AcceptsFrom: []string(r.AcceptsFrom), Guarded: r.Guarded, LeaseSeconds: pint(r.LeaseSeconds),
			Position: r.Position, ArchivedAt: ptime(r.ArchivedAt),
		})
	}
	return out, nil
}

// PutLane writes a new lane, or the writable fields of the stored one with its id.
func (s *Store) PutLane(ctx context.Context, l domain.Lane) error {
	return s.q(ctx).PutLane(ctx, sqlcdb.PutLaneParams{
		ID: l.ID, Key: l.Key, Name: l.Name, Description: nstr(l.Description), AcceptsFrom: pgarray.Text(l.AcceptsFrom),
		Guarded: l.Guarded, LeaseSeconds: nint(l.LeaseSeconds), Position: l.Position, ArchivedAt: ntime(l.ArchivedAt),
	})
}

// LockLanes takes the lanes' advisory lock until the transaction ends.
func (s *Store) LockLanes(ctx context.Context) error {
	return s.q(ctx).LockLanes(ctx)
}
