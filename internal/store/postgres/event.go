package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var (
	_ ops.EventStore       = (*Store)(nil)
	_ ops.IdempotencyStore = (*Store)(nil)
	_ ops.SettingStore     = (*Store)(nil)
)

// AppendEvent takes the next seq from event_counter, whose row stays locked until the commit
// (AR-08), stores the event and sets last_event_seq on its task.
func (s *Store) AppendEvent(ctx context.Context, e domain.Event) (int64, error) {
	q := s.q(ctx)
	changes, err := json.Marshal(e.Changes)
	if err != nil {
		return 0, fmt.Errorf("postgres: the changes of event %s: %w", e.ID, err)
	}
	if e.Changes == nil {
		changes = []byte("[]")
	}
	seq, err := q.TakeEventSeq(ctx)
	if err != nil {
		return 0, err
	}
	err = q.InsertEvent(ctx, sqlcdb.InsertEventParams{
		Seq: seq, ID: e.ID, OccurredAt: e.OccurredAt, ActorID: e.Actor, OnBehalfOf: nuuid(e.OnBehalfOf),
		SessionRef: nstr(e.SessionRef), WorkerLabel: nstr(e.WorkerLabel), Surface: string(e.Surface),
		Action: e.Action, Entity: string(e.Entity), EntityID: e.EntityID, TaskID: nuuid(e.TaskID),
		AttemptID: nuuid(e.AttemptID), Changes: changes, Reason: nstr(e.Reason),
		FromStatus: nstr(e.FromStatus), ToStatus: nstr(e.ToStatus), TaskVersion: nint(e.TaskVersion),
		RequestID: nstr(e.RequestID), IdempotencyKey: nstr(e.IdempotencyKey),
	})
	if err != nil {
		return 0, err
	}
	if e.TaskID != nil {
		if err := q.SetLastEventSeq(ctx, sqlcdb.SetLastEventSeqParams{ID: *e.TaskID, LastEventSeq: seq}); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// Events returns the events q selects, in seq order.
func (s *Store) Events(ctx context.Context, q ops.EventQuery) ([]domain.Event, error) {
	rows, err := s.q(ctx).ListEvents(ctx, sqlcdb.ListEventsParams{
		AfterSeq: q.After, ThroughSeq: q.Through, TaskID: nuuid(q.TaskID), Action: nstr(q.Action),
		Entity: nstr(q.Entity), MaxRows: int64(q.Limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Event, 0, len(rows))
	for _, r := range rows {
		e, err := eventOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func eventOf(r sqlcdb.Event) (domain.Event, error) {
	var changes []domain.Change
	if err := json.Unmarshal(r.Changes, &changes); err != nil {
		return domain.Event{}, fmt.Errorf("postgres: the changes of event %d: %w", r.Seq, err)
	}
	return domain.Event{
		Seq: r.Seq, ID: r.ID, OccurredAt: r.OccurredAt.UTC(), Actor: r.ActorID, OnBehalfOf: puuid(r.OnBehalfOf),
		SessionRef: pstr[string](r.SessionRef), WorkerLabel: pstr[string](r.WorkerLabel),
		Surface: domain.Surface(r.Surface), Action: r.Action, Entity: domain.Entity(r.Entity), EntityID: r.EntityID,
		TaskID: puuid(r.TaskID), AttemptID: puuid(r.AttemptID), Changes: changes, Reason: pstr[string](r.Reason),
		FromStatus: pstr[domain.Status](r.FromStatus), ToStatus: pstr[domain.Status](r.ToStatus),
		TaskVersion: pint(r.TaskVersion), RequestID: pstr[string](r.RequestID),
		IdempotencyKey: pstr[string](r.IdempotencyKey),
	}, nil
}

// HighWaterSeq is the counter's committed value: every event up to it is committed.
func (s *Store) HighWaterSeq(ctx context.Context) (int64, error) {
	return s.q(ctx).HighWaterSeq(ctx)
}
