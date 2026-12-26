package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var (
	_ ops.AttemptStore = (*Store)(nil)
	_ ops.Queue        = (*Store)(nil)
)

// InsertAttempt stores the attempt row; the partial unique index refuses a second open one (I-3).
func (s *Store) InsertAttempt(ctx context.Context, a domain.Attempt) error {
	return s.q(ctx).InsertAttempt(ctx, sqlcdb.InsertAttemptParams(attemptRow(a)))
}

// Attempt reads one attempt by its id, or returns ops.ErrNotFound.
func (s *Store) Attempt(ctx context.Context, id uuid.UUID) (domain.Attempt, error) {
	r, err := s.q(ctx).GetAttempt(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Attempt{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Attempt{}, err
	}
	return attemptOf(r), nil
}

// UpdateAttempt writes the columns an attempt's life changes.
func (s *Store) UpdateAttempt(ctx context.Context, a domain.Attempt) error {
	r := attemptRow(a)
	return s.q(ctx).UpdateAttempt(ctx, sqlcdb.UpdateAttemptParams{
		ID: r.ID, State: r.State, Outcome: r.Outcome, WorkerLabel: r.WorkerLabel, SessionRef: r.SessionRef, Model: r.Model,
		StartedAt: r.StartedAt, LeaseExpiresAt: r.LeaseExpiresAt, LastHeartbeatAt: r.LastHeartbeatAt,
		HeartbeatCount: r.HeartbeatCount, ProgressNote: r.ProgressNote, ProgressAt: r.ProgressAt, NudgeCount: r.NudgeCount,
		LastNudgeAt: r.LastNudgeAt, NotifiedSeq: r.NotifiedSeq, EndedAt: r.EndedAt, EndedBy: r.EndedBy, EndNote: r.EndNote,
		StaleCallAt: r.StaleCallAt, StaleCallCount: r.StaleCallCount, Summary: r.Summary, Changed: r.Changed,
		Commits: r.Commits, Verified: r.Verified, Findings: r.Findings, Next: r.Next, ResultRaw: r.ResultRaw,
		InputTokens: r.InputTokens, OutputTokens: r.OutputTokens, CacheReadTokens: r.CacheReadTokens,
		CacheWriteTokens: r.CacheWriteTokens, CostUsd: r.CostUsd, ToolCalls: r.ToolCalls, Turns: r.Turns,
		ActiveSeconds: r.ActiveSeconds, UsageDetail: r.UsageDetail,
	})
}

// TaskAttempts reads one task's attempts by number.
func (s *Store) TaskAttempts(ctx context.Context, task uuid.UUID) ([]domain.Attempt, error) {
	return attempts(s.q(ctx).ListTaskAttempts(ctx, task))
}

// OpenAttempts reads the open attempts of the lanes named, or of every lane.
func (s *Store) OpenAttempts(ctx context.Context, lanes []string) ([]domain.Attempt, error) {
	var l sql.NullString
	if lanes != nil {
		l = sql.NullString{String: strings.Join(lanes, ","), Valid: true}
	}
	return attempts(s.q(ctx).ListOpenAttempts(ctx, l))
}

// ListAttempts reads the attempts the query keeps, oldest claim first.
func (s *Store) ListAttempts(ctx context.Context, q ops.AttemptQuery) ([]domain.Attempt, error) {
	list := func(v []string) sql.NullString {
		if v == nil {
			return sql.NullString{}
		}
		return sql.NullString{String: strings.Join(v, ","), Valid: true}
	}
	ids := func(v []uuid.UUID) sql.NullString {
		if v == nil {
			return sql.NullString{}
		}
		s := make([]string, len(v))
		for i, id := range v {
			s[i] = id.String()
		}
		return list(s)
	}
	return attempts(s.q(ctx).ListAttemptsBy(ctx, sqlcdb.ListAttemptsByParams{
		Tasks: ids(q.Tasks), Holders: ids(q.Holders), ClaimedBy: ids(q.ClaimedBy), Lanes: list(q.Lanes),
		States: list(q.States), Outcomes: list(q.Outcomes),
	}))
}

// ExpiredAttempts reads the open leases that ran out by now, soonest first.
func (s *Store) ExpiredAttempts(ctx context.Context, now time.Time, limit int) ([]domain.Attempt, error) {
	return attempts(s.q(ctx).ListExpiredAttempts(ctx, sqlcdb.ListExpiredAttemptsParams{
		Now: now, RowLimit: rowLimit(limit),
	}))
}

// rowLimit is a row count as the statements take it. The core holds a page to PageMax and asks for
// one row more to learn whether others follow, so the count is not cut to PageMax here.
func rowLimit(n int) int32 {
	return int32(max(0, min(n, 1<<20))) // #nosec G115 -- bounded above
}

// ClaimNext is the claim statement of 01#7.3: one SELECT ... FOR UPDATE SKIP LOCKED. The statement
// does not see a child filed after it began, so the locked task is looked at once more; from then on
// no child can come (ParentTask), and the next pass sees the one that did and takes another task.
func (s *Store) ClaimNext(ctx context.Context, q ops.ClaimQuery) (uuid.UUID, error) {
	for {
		id, err := found(s.q(ctx).ClaimNext(ctx, sqlcdb.ClaimNextParams(claimParams(q))))
		if err != nil {
			return id, err
		}
		if split, err := s.q(ctx).HasChild(ctx, id); err != nil || !split {
			return id, err
		}
	}
}

// EligibleTasks reads the pull order's first tasks and how many are eligible.
func (s *Store) EligibleTasks(ctx context.Context, q ops.ClaimQuery, limit int) ([]uuid.UUID, int, error) {
	p := claimParams(q)
	ids, err := s.q(ctx).EligibleTasks(ctx, sqlcdb.EligibleTasksParams{
		Lanes: p.Lanes, AnyKind: p.AnyKind, AgentKind: p.AgentKind, Now: p.Now, Approved: p.Approved, RowLimit: rowLimit(limit),
	})
	if err != nil {
		return nil, 0, err
	}
	n, err := s.q(ctx).CountEligibleTasks(ctx, sqlcdb.CountEligibleTasksParams(p))
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, int(n), err
}

func claimParams(q ops.ClaimQuery) sqlcdb.ClaimNextParams {
	return sqlcdb.ClaimNextParams{Lanes: strings.Join(q.Lanes, ","), AnyKind: q.AnyKind, AgentKind: nstr(q.AgentKind), Now: q.Now, Approved: q.Approved}
}

func attempts(rows []sqlcdb.Attempt, err error) ([]domain.Attempt, error) {
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attempt, 0, len(rows))
	for _, r := range rows {
		out = append(out, attemptOf(r))
	}
	return out, nil
}

func attemptRow(a domain.Attempt) sqlcdb.Attempt {
	r, u := resultRow(a.Result), usageRow(a.Usage)
	return sqlcdb.Attempt{
		ID: a.ID, TaskID: a.TaskID, Number: a.Number, State: string(a.State), Outcome: nstr(a.Outcome),
		ClaimedBy: a.ClaimedBy, Holder: a.Holder, WorkerLabel: nstr(a.WorkerLabel), SessionRef: nstr(a.SessionRef),
		AgentKind: nstr(a.AgentKind), Model: nstr(a.Model), Lane: a.Lane, TaskLane: a.TaskLane,
		TaskVersionAtClaim: a.TaskVersionAtClaim, ContractSnapshot: a.ContractSnapshot, ClaimedAt: a.ClaimedAt,
		StartedAt: ntime(a.StartedAt), LeaseExpiresAt: ntime(a.LeaseExpiresAt), LastHeartbeatAt: ntime(a.LastHeartbeatAt),
		HeartbeatCount: a.HeartbeatCount, ProgressNote: nstr(a.ProgressNote), ProgressAt: ntime(a.ProgressAt),
		NudgeCount: a.NudgeCount, LastNudgeAt: ntime(a.LastNudgeAt), NotifiedSeq: a.NotifiedSeq, EndedAt: ntime(a.EndedAt),
		EndedBy: nuuid(a.EndedBy), EndNote: nstr(a.EndNote), StaleCallAt: ntime(a.StaleCallAt), StaleCallCount: a.StaleCallCount,
		Summary: r.Summary, Changed: r.Changed, Commits: r.Commits, Verified: r.Verified, Findings: r.Findings, Next: r.Next,
		ResultRaw: r.ResultRaw, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CacheReadTokens: u.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens, CostUsd: u.CostUsd, ToolCalls: u.ToolCalls, Turns: u.Turns,
		ActiveSeconds: u.ActiveSeconds, UsageDetail: u.UsageDetail,
	}
}

// usageRow is usage as its columns: a figure not known is NULL, never 0.
func usageRow(u domain.Usage) sqlcdb.Attempt {
	var detail *json.RawMessage
	if len(u.Detail) > 0 {
		detail = new(u.Detail)
	}
	return sqlcdb.Attempt{
		InputTokens: nint(u.InputTokens), OutputTokens: nint(u.OutputTokens), CacheReadTokens: nint(u.CacheReadTokens),
		CacheWriteTokens: nint(u.CacheWriteTokens), CostUsd: nstr(u.CostUSD), ToolCalls: nint(u.ToolCalls), Turns: nint(u.Turns),
		ActiveSeconds: nint(u.ActiveSeconds), UsageDetail: detail,
	}
}

// resultRow is a result as its columns: a list not reported is NULL, an empty one [] (08#7.2).
func resultRow(r domain.Result) sqlcdb.Attempt {
	return sqlcdb.Attempt{
		Summary: nstr(r.Summary), Changed: jsonList(r.Changed), Commits: jsonList(r.Commits), Verified: nstr(r.Verified),
		Findings: jsonList(r.Findings), Next: nstr(r.Next), ResultRaw: nstr(r.ResultRaw),
	}
}

// jsonList is a list as a jsonb value, nil (NULL) for a nil list.
func jsonList[T any](list []T) *json.RawMessage {
	if list == nil {
		return nil
	}
	b, _ := json.Marshal(list) //nolint:errchkjson // plain structs and strings always marshal
	return new(json.RawMessage(b))
}

// listOf reads a jsonb list back, nil for NULL. The column held what jsonList wrote.
func listOf[T any](b *json.RawMessage) []T {
	if b == nil {
		return nil
	}
	out := []T{}
	_ = json.Unmarshal(*b, &out)
	return out
}

func attemptOf(r sqlcdb.Attempt) domain.Attempt {
	return domain.Attempt{
		ID: r.ID, TaskID: r.TaskID, Number: r.Number, State: domain.AttemptState(r.State),
		Outcome: pstr[domain.AttemptOutcome](r.Outcome), ClaimedBy: r.ClaimedBy, Holder: r.Holder,
		WorkerLabel: pstr[string](r.WorkerLabel), SessionRef: pstr[string](r.SessionRef), AgentKind: pstr[string](r.AgentKind),
		Model: pstr[string](r.Model), Lane: r.Lane, TaskLane: r.TaskLane, TaskVersionAtClaim: r.TaskVersionAtClaim,
		ContractSnapshot: r.ContractSnapshot, ClaimedAt: r.ClaimedAt.UTC(), StartedAt: ptime(r.StartedAt),
		LeaseExpiresAt: ptime(r.LeaseExpiresAt), LastHeartbeatAt: ptime(r.LastHeartbeatAt), HeartbeatCount: r.HeartbeatCount,
		ProgressNote: pstr[string](r.ProgressNote), ProgressAt: ptime(r.ProgressAt), NudgeCount: r.NudgeCount,
		LastNudgeAt: ptime(r.LastNudgeAt), NotifiedSeq: r.NotifiedSeq, EndedAt: ptime(r.EndedAt), EndedBy: puuid(r.EndedBy),
		EndNote: pstr[string](r.EndNote), StaleCallAt: ptime(r.StaleCallAt), StaleCallCount: r.StaleCallCount,
		Summary: pstr[string](r.Summary), Changed: listOf[domain.ChangedFile](r.Changed), Commits: listOf[domain.CommitRef](r.Commits),
		Verified: pstr[string](r.Verified), Findings: listOf[string](r.Findings), Next: pstr[string](r.Next),
		ResultRaw: pstr[string](r.ResultRaw), Usage: usageOf(r),
	}
}

// usageOf reads the usage columns back.
func usageOf(r sqlcdb.Attempt) domain.Usage {
	u := domain.Usage{
		InputTokens: pint(r.InputTokens), OutputTokens: pint(r.OutputTokens), CacheReadTokens: pint(r.CacheReadTokens),
		CacheWriteTokens: pint(r.CacheWriteTokens), CostUSD: pstr[string](r.CostUsd), ToolCalls: pint(r.ToolCalls),
		Turns: pint(r.Turns), ActiveSeconds: pint(r.ActiveSeconds),
	}
	if r.UsageDetail != nil {
		u.Detail = *r.UsageDetail
	}
	return u
}
