package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.ViewStore = (*Store)(nil)

// Views reads every view, by position and then name.
func (s *Store) Views(ctx context.Context) ([]domain.View, error) {
	rows, err := s.q(ctx).ListViews(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.View, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.View{
			ID: r.ID, Slug: r.Slug, Name: r.Name, Kind: domain.ViewKind(r.Kind), Query: r.Query, IsDefault: r.IsDefault,
			Position: r.Position, Builtin: r.Builtin, Hidden: r.Hidden, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
			Version: r.Version,
		})
	}
	return out, nil
}

// PutView writes a new view, or the changeable fields of the stored one with its id.
func (s *Store) PutView(ctx context.Context, v domain.View) error {
	return s.q(ctx).PutView(ctx, sqlcdb.PutViewParams{
		ID: v.ID, Slug: v.Slug, Name: v.Name, Kind: string(v.Kind), Query: v.Query, IsDefault: v.IsDefault,
		Position: v.Position, Builtin: v.Builtin, Hidden: v.Hidden, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
		Version: v.Version,
	})
}

// DeleteView removes the view with id, unless it is built in.
func (s *Store) DeleteView(ctx context.Context, id uuid.UUID) error {
	return s.q(ctx).DeleteView(ctx, id)
}

// LockViews takes the views' advisory lock until the transaction ends.
func (s *Store) LockViews(ctx context.Context) error {
	return s.q(ctx).LockViews(ctx)
}
