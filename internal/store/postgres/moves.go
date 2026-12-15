package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// StatusMoves reads the status events of the live tasks q selects, by task id, oldest first.
func (s *Store) StatusMoves(ctx context.Context, q ops.MoveQuery) ([]ops.TaskMoves, error) {
	p := sqlcdb.StatusMovesParams{ExitedSince: sql.NullTime{Time: q.ExitedSince, Valid: !q.ExitedSince.IsZero()}}
	if q.Tasks != nil {
		ids := make([]string, len(q.Tasks))
		for i, id := range q.Tasks {
			ids[i] = id.String()
		}
		p.TaskIds = sql.NullString{String: strings.Join(ids, ","), Valid: true}
	}
	rows, err := s.q(ctx).StatusMoves(ctx, p)
	if err != nil {
		return nil, err
	}
	out := []ops.TaskMoves{}
	for _, r := range rows {
		if n := len(out); n == 0 || out[n-1].Task != r.TaskID {
			out = append(out, ops.TaskMoves{Task: r.TaskID, Parent: r.Parent})
		}
		from := domain.StatusNew
		if r.FromStatus.Valid {
			from = domain.Status(r.FromStatus.String)
		}
		m := &out[len(out)-1]
		m.Moves = append(m.Moves, flow.Move{At: r.OccurredAt.UTC(), From: from, To: domain.Status(r.ToStatus)})
	}
	return out, nil
}
