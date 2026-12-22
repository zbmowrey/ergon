package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// TryLockIdempotencyKey takes a transaction-scoped advisory lock on the actor's key, without
// waiting. Outside a transaction the lock would end with the statement: call it in a unit.
func (s *Store) TryLockIdempotencyKey(ctx context.Context, actor uuid.UUID, key string) (bool, error) {
	return s.q(ctx).TryLockIdempotencyKey(ctx, sqlcdb.TryLockIdempotencyKeyParams{ActorID: actor, Key: key})
}

// IdempotencyRecord reads the record of the actor's key, or returns ops.ErrNotFound.
func (s *Store) IdempotencyRecord(ctx context.Context, actor uuid.UUID, key string) (ops.IdempotencyRecord, error) {
	r, err := s.q(ctx).GetIdempotencyRecord(ctx, sqlcdb.GetIdempotencyRecordParams{ActorID: actor, Key: key})
	if errors.Is(err, sql.ErrNoRows) {
		return ops.IdempotencyRecord{}, ops.ErrNotFound
	}
	if err != nil {
		return ops.IdempotencyRecord{}, err
	}
	out := ops.IdempotencyRecord{
		Actor: r.ActorID, Key: r.Key, Operation: r.Operation, Answer: r.Answer, CreatedAt: r.CreatedAt.UTC(),
	}
	copy(out.Fingerprint[:], r.Fingerprint)
	return out, nil
}

// PutIdempotencyRecord stores r in place of the record of the same actor and key.
func (s *Store) PutIdempotencyRecord(ctx context.Context, r ops.IdempotencyRecord) error {
	return s.q(ctx).PutIdempotencyRecord(ctx, sqlcdb.PutIdempotencyRecordParams{
		ActorID: r.Actor, Key: r.Key, Operation: r.Operation, Fingerprint: r.Fingerprint[:],
		Answer: r.Answer, CreatedAt: r.CreatedAt,
	})
}

// DeleteIdempotencyRecords deletes at most limit records created at or before through.
func (s *Store) DeleteIdempotencyRecords(ctx context.Context, through time.Time, limit int) (int, error) {
	n, err := s.q(ctx).DeleteIdempotencyRecords(ctx, sqlcdb.DeleteIdempotencyRecordsParams{Through: through, MaxRows: int32(limit)}) //nolint:gosec // the limit is ops.PruneBatch
	return int(n), err
}

// Setting reads a setting's value, or returns ops.ErrNotFound when it was never set.
func (s *Store) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	v, err := s.q(ctx).GetSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ops.ErrNotFound
	}
	return v, err
}

// Settings reads every setting that was set, by key.
func (s *Store) Settings(ctx context.Context) ([]ops.StoredSetting, error) {
	rows, err := s.q(ctx).ListSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ops.StoredSetting, 0, len(rows))
	for _, r := range rows {
		out = append(out, ops.StoredSetting{Key: r.Key, Value: r.Value, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

// PutSetting stores a setting's value as of at.
func (s *Store) PutSetting(ctx context.Context, key string, value json.RawMessage, at time.Time) error {
	return s.q(ctx).PutSetting(ctx, sqlcdb.PutSettingParams{Key: key, Value: value, UpdatedAt: at})
}
