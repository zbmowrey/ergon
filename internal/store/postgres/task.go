package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.TaskStore = (*Store)(nil)

// NextTaskNumber takes the next value of the task_number sequence (never rolled back).
func (s *Store) NextTaskNumber(ctx context.Context) (int64, error) {
	return s.q(ctx).NextTaskNumber(ctx)
}

// LastOrdinal is the greatest ordinal of the band (the column sorts byte by byte), "" if none.
func (s *Store) LastOrdinal(ctx context.Context, p domain.Priority) (string, error) {
	return s.q(ctx).LastOrdinal(ctx, string(p))
}

// OrdinalNext reads a task's neighbour in its band, one lookup on the (priority, ordinal) index.
func (s *Store) OrdinalNext(ctx context.Context, p domain.Priority, of string, above bool, except uuid.UUID) (string, error) {
	if above {
		return s.q(ctx).OrdinalAbove(ctx, sqlcdb.OrdinalAboveParams{Priority: string(p), Of: of, Mover: except})
	}
	return s.q(ctx).OrdinalBelow(ctx, sqlcdb.OrdinalBelowParams{Priority: string(p), Of: of, Mover: except})
}

// LockOrder takes the order's advisory lock until the transaction ends.
func (s *Store) LockOrder(ctx context.Context) error {
	return s.q(ctx).LockOrder(ctx)
}

// InsertTask stores the task row and one task_tags row per tag.
func (s *Store) InsertTask(ctx context.Context, t domain.Task) error {
	q := s.q(ctx)
	if err := q.InsertTask(ctx, sqlcdb.InsertTaskParams(taskRow(t))); err != nil {
		return err
	}
	for _, tag := range t.Tags {
		if err := q.InsertTaskTag(ctx, sqlcdb.InsertTaskTagParams{TaskID: t.ID, Tag: tag}); err != nil {
			return err
		}
	}
	return nil
}

// Task reads one task with its tags, or returns ops.ErrNotFound.
func (s *Store) Task(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	row, err := s.q(ctx).GetTask(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Task{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Task{}, err
	}
	t := taskOf(row.Task)
	t.Tags = strings.Fields(row.TagList)
	return t, nil
}

// TaskForUpdate takes the task's row lock (FOR NO KEY UPDATE) and its parent's key share, so that no
// write waits for the parent once it has added a tag, and then reads the task.
func (s *Store) TaskForUpdate(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	if _, err := found(s.q(ctx).LockTask(ctx, id)); err != nil {
		return domain.Task{}, err
	}
	if err := s.q(ctx).LockParent(ctx, id); err != nil {
		return domain.Task{}, err
	}
	return s.Task(ctx, id)
}

// LockTaskKey takes the task's full row lock (FOR UPDATE), which a change of external_ref needs.
func (s *Store) LockTaskKey(ctx context.Context, id uuid.UUID) error {
	return s.q(ctx).LockTaskKey(ctx, id)
}

// ParentTask takes the task's key share (FOR KEY SHARE) and then reads it.
func (s *Store) ParentTask(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	if err := s.q(ctx).ShareTaskKey(ctx, id); err != nil {
		return domain.Task{}, err
	}
	return s.Task(ctx, id)
}

// UpdateTask writes the task row and replaces its task_tags rows.
func (s *Store) UpdateTask(ctx context.Context, t domain.Task) error {
	q := s.q(ctx)
	if _, err := found(q.LockTask(ctx, t.ID)); err != nil {
		return err
	}
	err := q.LockParent(ctx, t.ID)
	if err == nil {
		err = q.UpdateTask(ctx, sqlcdb.UpdateTaskParams(taskRow(t)))
	}
	if err == nil {
		err = q.DeleteTaskTags(ctx, t.ID)
	}
	for _, tag := range t.Tags {
		if err == nil {
			err = q.InsertTaskTag(ctx, sqlcdb.InsertTaskTagParams{TaskID: t.ID, Tag: tag})
		}
	}
	return err
}

// TaskIDByNumber finds a task by its number.
func (s *Store) TaskIDByNumber(ctx context.Context, n int64) (uuid.UUID, error) {
	return found(s.q(ctx).TaskIDByNumber(ctx, n))
}

// TaskIDByExternalRef finds a task by its external_ref.
func (s *Store) TaskIDByExternalRef(ctx context.Context, ref string) (uuid.UUID, error) {
	return found(s.q(ctx).TaskIDByExternalRef(ctx, sql.NullString{String: ref, Valid: true}))
}

// NearestTaskNumbers reads the numbers of the live tasks nearest to n, nearest first.
func (s *Store) NearestTaskNumbers(ctx context.Context, n int64, limit int) ([]int64, error) {
	return s.q(ctx).NearestTaskNumbers(ctx, sqlcdb.NearestTaskNumbersParams{Target: n, RowLimit: int32(min(limit, domain.PageMax))}) //nolint:gosec // at most PageMax
}

// CountTasks counts the tasks not deleted.
func (s *Store) CountTasks(ctx context.Context) (int, error) {
	n, err := s.q(ctx).CountTasks(ctx)
	return int(n), err
}

// CountTasksByStatus counts the tasks not deleted in each status; a status with none is absent.
func (s *Store) CountTasksByStatus(ctx context.Context) (map[domain.Status]int, error) {
	rows, err := s.q(ctx).CountTasksByStatus(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[domain.Status]int, len(rows))
	for _, r := range rows {
		out[domain.Status(r.Status)] = int(r.Tasks)
	}
	return out, nil
}

func found(id uuid.UUID, err error) (uuid.UUID, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, ops.ErrNotFound
	}
	return id, err
}

// taskRow is t as a row of tasks (the key and the tags are not columns of it).
func taskRow(t domain.Task) sqlcdb.Task {
	return sqlcdb.Task{
		ID: t.ID, Number: t.Number, Title: t.Title, Description: nstr(t.Description), Type: string(t.Type),
		ExternalRef: nstr(t.ExternalRef), CreatedBy: t.CreatedBy, SourceKind: nstr(t.SourceKind),
		SourceRef: nstr(t.SourceRef), SourceUrl: nstr(t.SourceURL), OwnerWords: nstr(t.OwnerWords),
		Project: nstr(t.Project), Repo: nstr(t.Repo), Area: nstr(t.Area),
		Status: string(t.Status), StatusReason: nstr(t.StatusReason), StatusNote: nstr(t.StatusNote),
		BlockedOn: nstr(t.BlockedOn), ResumeStatus: nstr(t.ResumeStatus), Resolution: nstr(t.Resolution),
		Priority: string(t.Priority), Ordinal: t.Ordinal, Version: t.Version,
		Effort: nint(t.Effort), Impact: nint(t.Impact), Confidence: nint(t.Confidence), Risk: nstr(t.Risk),
		Reversible: nbool(t.Reversible), ExpectedMinutes: nint(t.ExpectedMinutes),
		Lane: nstr(t.Lane), ReasoningEffort: nstr(t.ReasoningEffort), AgentKind: nstr(t.AgentKind),
		RequiresApproval: t.RequiresApproval, ApprovedAt: ntime(t.ApprovedAt), ApprovedBy: nuuid(t.ApprovedBy),
		ReviewRequired: t.ReviewRequired,
		Goal:           nstr(t.Goal), Scope: nstr(t.Scope), AllowedChanges: nstr(t.AllowedChanges),
		Verification: nstr(t.Verification), Prohibited: nstr(t.Prohibited), DataHandling: nstr(t.DataHandling),
		KnownContext: nstr(t.KnownContext), Deliverable: nstr(t.Deliverable), Escalation: nstr(t.Escalation),
		ParentID: nuuid(t.ParentID), CurrentAttemptID: nuuid(t.CurrentAttemptID), AttemptCount: t.AttemptCount,
		ResultAttemptID: nuuid(t.ResultAttemptID), LastEventSeq: t.LastEventSeq,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, LastActivityAt: t.LastActivityAt,
		StatusChangedAt: t.StatusChangedAt, FirstReadyAt: ntime(t.FirstReadyAt), ReadyAt: ntime(t.ReadyAt),
		FirstClaimedAt: ntime(t.FirstClaimedAt), FirstStartedAt: ntime(t.FirstStartedAt),
		ClosedAt: ntime(t.ClosedAt), DueAt: ntime(t.DueAt), NotBefore: ntime(t.NotBefore),
		DeletedAt: ntime(t.DeletedAt), Custom: t.Custom,
	}
}

// taskOf is the task a row holds, times in UTC; the caller adds the tags.
func taskOf(r sqlcdb.Task) domain.Task {
	return domain.Task{
		ID: r.ID, Number: r.Number, Title: r.Title, Description: pstr[string](r.Description),
		Type: domain.TaskType(r.Type), ExternalRef: pstr[string](r.ExternalRef), CreatedBy: r.CreatedBy,
		SourceKind: pstr[domain.SourceKind](r.SourceKind), SourceRef: pstr[string](r.SourceRef),
		SourceURL: pstr[string](r.SourceUrl), OwnerWords: pstr[string](r.OwnerWords),
		Project: pstr[string](r.Project), Repo: pstr[string](r.Repo), Area: pstr[string](r.Area),
		Status: domain.Status(r.Status), StatusReason: pstr[domain.StatusReason](r.StatusReason),
		StatusNote: pstr[string](r.StatusNote), BlockedOn: pstr[string](r.BlockedOn),
		ResumeStatus: pstr[domain.Status](r.ResumeStatus), Resolution: pstr[domain.Resolution](r.Resolution),
		Priority: domain.Priority(r.Priority), Ordinal: r.Ordinal, Version: r.Version,
		Effort: pint(r.Effort), Impact: pint(r.Impact), Confidence: pint(r.Confidence),
		Risk: pstr[domain.Risk](r.Risk), Reversible: pbool(r.Reversible), ExpectedMinutes: pint(r.ExpectedMinutes),
		Lane: pstr[string](r.Lane), ReasoningEffort: pstr[domain.ReasoningEffort](r.ReasoningEffort),
		AgentKind: pstr[string](r.AgentKind), RequiresApproval: r.RequiresApproval,
		ApprovedAt: ptime(r.ApprovedAt), ApprovedBy: puuid(r.ApprovedBy), ReviewRequired: r.ReviewRequired,
		Goal: pstr[string](r.Goal), Scope: pstr[string](r.Scope), AllowedChanges: pstr[string](r.AllowedChanges),
		Verification: pstr[string](r.Verification), Prohibited: pstr[string](r.Prohibited),
		DataHandling: pstr[string](r.DataHandling), KnownContext: pstr[string](r.KnownContext),
		Deliverable: pstr[string](r.Deliverable), Escalation: pstr[string](r.Escalation),
		ParentID: puuid(r.ParentID), CurrentAttemptID: puuid(r.CurrentAttemptID), AttemptCount: r.AttemptCount,
		ResultAttemptID: puuid(r.ResultAttemptID), LastEventSeq: r.LastEventSeq,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), LastActivityAt: r.LastActivityAt.UTC(),
		StatusChangedAt: r.StatusChangedAt.UTC(), FirstReadyAt: ptime(r.FirstReadyAt), ReadyAt: ptime(r.ReadyAt),
		FirstClaimedAt: ptime(r.FirstClaimedAt), FirstStartedAt: ptime(r.FirstStartedAt),
		ClosedAt: ptime(r.ClosedAt), DueAt: ptime(r.DueAt), NotBefore: ptime(r.NotBefore),
		DeletedAt: ptime(r.DeletedAt), Custom: r.Custom,
	}
}

// The null helpers: a nil pointer is SQL null and back (02#1: nil is null, never a zero).

func nstr[T ~string](p *T) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: string(*p), Valid: true}
}

func pstr[T ~string](n sql.NullString) *T {
	if !n.Valid {
		return nil
	}
	v := T(n.String)
	return &v
}

func nint(p *int64) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *p, Valid: true}
}

func pint(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

func nbool(p *bool) sql.NullBool {
	if p == nil {
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: *p, Valid: true}
}

func pbool(n sql.NullBool) *bool {
	if !n.Valid {
		return nil
	}
	return &n.Bool
}

func ntime(p *time.Time) sql.NullTime { return nullTime(p) }

func ptime(n sql.NullTime) *time.Time {
	if !n.Valid {
		return nil
	}
	t := n.Time.UTC()
	return &t
}

func nuuid(p *uuid.UUID) uuid.NullUUID {
	if p == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *p, Valid: true}
}

func puuid(n uuid.NullUUID) *uuid.UUID {
	if !n.Valid {
		return nil
	}
	return &n.UUID
}
