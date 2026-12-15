package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.LinkStore = (*Store)(nil)

// InsertLink stores the link row.
func (s *Store) InsertLink(ctx context.Context, l domain.Link) error {
	return s.q(ctx).InsertLink(ctx, sqlcdb.InsertLinkParams{
		ID: l.ID, FromTaskID: l.From, ToTaskID: l.To, Kind: l.Kind, Note: nstr(l.Note), CreatedBy: l.CreatedBy, CreatedAt: l.CreatedAt,
	})
}

// Link reads one link by its id, or returns ops.ErrNotFound.
func (s *Store) Link(ctx context.Context, id uuid.UUID) (domain.Link, error) {
	return oneLink(s.q(ctx).GetLink(ctx, id))
}

// FindLink reads the link of kind from one task to another, or returns ops.ErrNotFound.
func (s *Store) FindLink(ctx context.Context, from, to uuid.UUID, kind string) (domain.Link, error) {
	return oneLink(s.q(ctx).FindLink(ctx, sqlcdb.FindLinkParams{FromTaskID: from, ToTaskID: to, Kind: kind}))
}

// DeleteLink removes the link row (LK-4).
func (s *Store) DeleteLink(ctx context.Context, id uuid.UUID) error {
	return s.q(ctx).DeleteLink(ctx, id)
}

// TaskLinks reads a task's links from either end, oldest first.
func (s *Store) TaskLinks(ctx context.Context, task uuid.UUID) ([]domain.Link, error) {
	return manyLinks(s.q(ctx).ListTaskLinks(ctx, task))
}

// DependsOn reads the depends_on links out of one task.
func (s *Store) DependsOn(ctx context.Context, task uuid.UUID) ([]domain.Link, error) {
	return manyLinks(s.q(ctx).ListDependsOn(ctx, task))
}

// DependsOnOf reads the depends_on links out of any of tasks.
func (s *Store) DependsOnOf(ctx context.Context, tasks []uuid.UUID) ([]domain.Link, error) {
	ids := make([]string, len(tasks))
	for i, id := range tasks {
		ids[i] = id.String()
	}
	return manyLinks(s.q(ctx).ListDependsOnOf(ctx, strings.Join(ids, ",")))
}

// LockGraph takes the instance's graph lock until the transaction ends.
func (s *Store) LockGraph(ctx context.Context) error {
	return s.q(ctx).LockGraph(ctx)
}

func oneLink(r sqlcdb.Link, err error) (domain.Link, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Link{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Link{}, err
	}
	return linkOf(r), nil
}

func manyLinks(rows []sqlcdb.Link, err error) ([]domain.Link, error) {
	if err != nil {
		return nil, err
	}
	out := make([]domain.Link, 0, len(rows))
	for _, r := range rows {
		out = append(out, linkOf(r))
	}
	return out, nil
}

func linkOf(r sqlcdb.Link) domain.Link {
	return domain.Link{
		ID: r.ID, From: r.FromTaskID, To: r.ToTaskID, Kind: r.Kind, Note: pstr[string](r.Note),
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.UTC(),
	}
}
