package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/pgarray"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.ActorStore = (*Store)(nil)

// Actor reads one actor by id, or returns ops.ErrNotFound.
func (s *Store) Actor(ctx context.Context, id uuid.UUID) (domain.Actor, error) {
	return actorOrNotFound(s.q(ctx).GetActor(ctx, id))
}

// ActorByHandle reads one actor by handle, or returns ops.ErrNotFound.
func (s *Store) ActorByHandle(ctx context.Context, handle string) (domain.Actor, error) {
	return actorOrNotFound(s.q(ctx).GetActorByHandle(ctx, handle))
}

// Actors reads every actor, by handle.
func (s *Store) Actors(ctx context.Context) ([]domain.Actor, error) {
	rows, err := s.q(ctx).ListActors(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Actor, 0, len(rows))
	for _, r := range rows {
		out = append(out, actorOf(r))
	}
	return out, nil
}

// PutActor writes a new actor, or the writable fields of the stored one with its id.
func (s *Store) PutActor(ctx context.Context, a domain.Actor) error {
	caps := make(pgarray.Text, 0, len(a.Capabilities))
	for _, c := range a.Capabilities {
		caps = append(caps, string(c))
	}
	return s.q(ctx).PutActor(ctx, sqlcdb.PutActorParams{
		ID: a.ID, Handle: a.Handle, DisplayName: a.DisplayName, Kind: string(a.Kind), AgentKind: nstr(a.AgentKind),
		Capabilities: caps, IsOwner: a.IsOwner, CreatedAt: a.CreatedAt, DisabledAt: ntime(a.DisabledAt),
		LastSeenAt: ntime(a.LastSeenAt), HeldAt: ntime(a.HeldAt), HeldBy: nuuid(a.HeldBy), HeldReason: nstr(a.HeldReason),
	})
}

func actorOrNotFound(r sqlcdb.Actor, err error) (domain.Actor, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Actor{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Actor{}, err
	}
	return actorOf(r), nil
}

// actorOf is the actor a row holds, times in UTC.
func actorOf(r sqlcdb.Actor) domain.Actor {
	caps := make([]domain.Capability, 0, len(r.Capabilities))
	for _, c := range r.Capabilities {
		caps = append(caps, domain.Capability(c))
	}
	return domain.Actor{
		ID: r.ID, Handle: r.Handle, DisplayName: r.DisplayName, Kind: domain.ActorKind(r.Kind),
		AgentKind: pstr[string](r.AgentKind), Capabilities: caps, IsOwner: r.IsOwner, CreatedAt: r.CreatedAt.UTC(),
		DisabledAt: ptime(r.DisabledAt), LastSeenAt: ptime(r.LastSeenAt),
		HeldAt: ptime(r.HeldAt), HeldBy: puuid(r.HeldBy), HeldReason: pstr[string](r.HeldReason),
	}
}
