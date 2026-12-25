package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/pgarray"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// The one query whose shape is decided at run time (01#7.1): task.list's filters and sort, built
// by hand with parameters only. Every column name and keyword below is a constant; every value a
// caller sends travels as a parameter. The store contract suite holds its answers to
// domain.ListTasks over generated tasks (TS-3).

// taskColumns are the columns of tasks in the order of InsertTask, which taskTargets scans.
const taskColumns = `id, number, title, description, type, external_ref, created_by, source_kind, source_ref,
source_url, owner_words, project, repo, area, status, status_reason, status_note, blocked_on, resume_status,
resolution, priority, ordinal, version, effort, impact, confidence, risk, reversible, expected_minutes, lane,
reasoning_effort, agent_kind, requires_approval, approved_at, approved_by, review_required, goal, scope,
allowed_changes, verification, prohibited, data_handling, known_context, deliverable, escalation, parent_id,
current_attempt_id, attempt_count, result_attempt_id, last_event_seq, created_at, updated_at, last_activity_at,
status_changed_at, first_ready_at, ready_at, first_claimed_at, first_started_at, closed_at, due_at, not_before,
deleted_at, custom`

// colNumber breaks every tie (04#7.3).
const colNumber = "number"

// rankSQL is the priority's place in the one order (domain.PriorityRank).
const rankSQL = "CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END"

// sortColumns are the time columns a list sorts by.
var sortColumns = map[domain.SortKey]string{ //nolint:gochecknoglobals // a read-only table of column names
	domain.SortCreatedAt: "created_at", domain.SortUpdatedAt: "updated_at",
	domain.SortStatusChangedAt: "status_changed_at", domain.SortDueAt: "due_at",
}

// ListTasks reads one page in one statement: the rows and their tags describe one moment.
func (s *Store) ListTasks(ctx context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	b := &listSQL{}
	b.filter(q.Query.Filter)
	keys := b.sortKeys(q.Query.Sort)
	if q.After != nil {
		b.after(q.Query.Sort, keys, *q.After)
	}
	dir := " ASC"
	if q.Query.Sort.Desc {
		dir = " DESC"
	}
	query := "SELECT " + taskColumns + ",\ncoalesce((SELECT string_agg(tag, ' ' ORDER BY tag) FROM task_tags WHERE task_id = tasks.id), '')::text\n" +
		"FROM tasks WHERE " + strings.Join(b.where, " AND ") + " ORDER BY " + strings.Join(keys, dir+", ") + dir +
		" LIMIT " + b.arg(min(q.Limit, 1<<20))
	rows, err := s.handle(ctx).QueryContext(ctx, query, b.args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Task{}
	for rows.Next() {
		var r sqlcdb.Task
		var tags string
		if err := rows.Scan(append(taskTargets(&r), &tags)...); err != nil {
			return nil, err
		}
		t := taskOf(r)
		t.Tags = strings.Fields(tags)
		out = append(out, t)
	}
	return out, rows.Err()
}

// listSQL gathers the conditions, ANDed, and their parameters.
type listSQL struct {
	where []string
	args  []any
}

func (b *listSQL) arg(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}

func (b *listSQL) cond(c string) { b.where = append(b.where, c) }

// anyOf is "column is one of values"; no values is no condition.
func anyOf[T ~string](b *listSQL, column string, values []T) {
	if len(values) == 0 {
		return
	}
	words := make(pgarray.Text, 0, len(values))
	for _, v := range values {
		words = append(words, string(v))
	}
	b.cond(column + " = ANY(" + b.arg(words) + "::text[])")
}

func (b *listSQL) time(column, op string, at *time.Time) {
	if at != nil {
		b.cond(column + " " + op + " " + b.arg(*at))
	}
}

func (b *listSQL) filter(f domain.TaskFilter) {
	b.cond("TRUE")
	switch {
	case len(f.Statuses) > 0:
		anyOf(b, "status", f.Statuses)
	case !f.IncludeClosed:
		b.cond("status NOT IN ('done', 'dropped')")
	}
	switch f.Deleted {
	case domain.DeletedInclude:
	case domain.DeletedOnly:
		b.cond("deleted_at IS NOT NULL")
	case domain.DeletedExclude:
		fallthrough
	default:
		b.cond("deleted_at IS NULL")
	}
	anyOf(b, "type", f.Types)
	anyOf(b, "priority", f.Priorities)
	anyOf(b, "lane", f.Lanes)
	anyOf(b, "project", f.Projects)
	anyOf(b, "repo", f.Repos)
	anyOf(b, "area", f.Areas)
	anyOf(b, "risk", f.Risks)
	anyOf(b, "resolution", f.Resolutions)
	anyOf(b, "reasoning_effort", f.Efforts)
	anyOf(b, "agent_kind", f.AgentKinds)
	b.relations(f)
	b.beside(f)
	b.time("created_at", ">", f.CreatedAfter)
	b.time("created_at", "<", f.CreatedBefore)
	b.time("updated_at", ">", f.UpdatedAfter)
	b.time("closed_at", ">", f.ClosedAfter)
	b.time("due_at", "<", f.DueBefore)
}

// relations are the filters on tags, the parent, the filer and external_ref.
func (b *listSQL) relations(f domain.TaskFilter) {
	if len(f.Tags) > 0 {
		b.cond("NOT EXISTS (SELECT 1 FROM unnest(" + b.arg(pgarray.Text(f.Tags)) + "::text[]) AS w (tag) " +
			"WHERE NOT EXISTS (SELECT 1 FROM task_tags AS h WHERE h.task_id = tasks.id AND h.tag = w.tag))")
	}
	if len(f.AnyTags) > 0 {
		b.cond("EXISTS (SELECT 1 FROM task_tags AS h WHERE h.task_id = tasks.id AND h.tag = ANY(" + b.arg(pgarray.Text(f.AnyTags)) + "::text[]))")
	}
	switch {
	case f.TopLevel:
		b.cond("parent_id IS NULL")
	case f.Parent != nil:
		b.cond("parent_id = " + b.arg(*f.Parent))
	}
	if f.CreatedBy != nil {
		b.cond("created_by = " + b.arg(*f.CreatedBy))
	}
	if f.ExternalRef != nil {
		b.cond("external_ref = " + b.arg(*f.ExternalRef))
	}
}

// beside are the filters on the open attempt's holder and on waiting_on_owner (TaskFilter.RelationsMatch).
func (b *listSQL) beside(f domain.TaskFilter) {
	if len(f.Holders) > 0 {
		b.cond("EXISTS (SELECT 1 FROM attempts AS o JOIN actors AS w ON w.id = o.holder " +
			"WHERE o.task_id = tasks.id AND o.state <> 'ended' AND w.handle = ANY(" + b.arg(pgarray.Text(f.Holders)) + "::text[]))")
	}
	if f.WaitingOnOwner != nil {
		b.cond("(status IN ('needs_owner', 'in_review') OR EXISTS (SELECT 1 FROM questions AS k " +
			"WHERE k.task_id = tasks.id AND k.state = 'open')) = " + b.arg(*f.WaitingOnOwner) + "::boolean")
	}
}

// sortKeys are the expressions the list is ordered by, in domain.TaskSort.Compare's order.
func (b *listSQL) sortKeys(s domain.TaskSort) []string {
	switch s.Key {
	case domain.SortOrder:
		return []string{rankSQL, "ordinal", colNumber}
	case domain.SortNumber:
		return []string{colNumber}
	case domain.SortCreatedAt, domain.SortUpdatedAt, domain.SortStatusChangedAt, domain.SortDueAt:
	}
	c := sortColumns[s.Key]
	return []string{"(" + c + " IS NULL)", "coalesce(" + c + ", '-infinity')", colNumber}
}

// after keeps the tasks past p: a row comparison over the sort's keys.
func (b *listSQL) after(s domain.TaskSort, keys []string, p domain.Position) {
	var values []string
	switch s.Key {
	case domain.SortOrder:
		values = []string{b.arg(p.Rank), b.arg(p.Ordinal) + "::text COLLATE \"C\"", b.arg(p.Number)}
	case domain.SortNumber:
		values = []string{b.arg(p.Number)}
	case domain.SortCreatedAt, domain.SortUpdatedAt, domain.SortStatusChangedAt, domain.SortDueAt:
		at := "'-infinity'::timestamptz"
		if p.At != nil {
			at = b.arg(*p.At) + "::timestamptz"
		}
		values = []string{b.arg(p.At == nil) + "::boolean", at, b.arg(p.Number)}
	}
	op := " > "
	if s.Desc {
		op = " < "
	}
	b.cond("(" + strings.Join(keys, ", ") + ")" + op + "(" + strings.Join(values, ", ") + ")")
}

// taskTargets are the fields of r in the order of taskColumns.
func taskTargets(r *sqlcdb.Task) []any {
	return []any{
		&r.ID, &r.Number, &r.Title, &r.Description, &r.Type, &r.ExternalRef, &r.CreatedBy, &r.SourceKind, &r.SourceRef,
		&r.SourceUrl, &r.OwnerWords, &r.Project, &r.Repo, &r.Area, &r.Status, &r.StatusReason, &r.StatusNote, &r.BlockedOn,
		&r.ResumeStatus, &r.Resolution, &r.Priority, &r.Ordinal, &r.Version, &r.Effort, &r.Impact, &r.Confidence, &r.Risk,
		&r.Reversible, &r.ExpectedMinutes, &r.Lane, &r.ReasoningEffort, &r.AgentKind, &r.RequiresApproval, &r.ApprovedAt,
		&r.ApprovedBy, &r.ReviewRequired, &r.Goal, &r.Scope, &r.AllowedChanges, &r.Verification, &r.Prohibited,
		&r.DataHandling, &r.KnownContext, &r.Deliverable, &r.Escalation, &r.ParentID, &r.CurrentAttemptID, &r.AttemptCount,
		&r.ResultAttemptID, &r.LastEventSeq, &r.CreatedAt, &r.UpdatedAt, &r.LastActivityAt, &r.StatusChangedAt,
		&r.FirstReadyAt, &r.ReadyAt, &r.FirstClaimedAt, &r.FirstStartedAt, &r.ClosedAt, &r.DueAt, &r.NotBefore,
		&r.DeletedAt, &r.Custom,
	}
}
