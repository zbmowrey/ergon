package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

// task.search's query (04#7.6, 01#7.5), built by hand like task.list's: the filters are
// listSQL's. The two vectors repeat the expressions of the indexes of 0016_task_search.sql
// exactly, so the planner uses them; change one only with a migration that changes the other.

const (
	taskVector = `(setweight(to_tsvector('english'::regconfig, title), 'A')
	|| setweight(to_tsvector('english'::regconfig, coalesce(owner_words, '') || ' ' || coalesce(description, '')), 'B')
	|| setweight(to_tsvector('english'::regconfig, coalesce(goal, '') || ' ' || coalesce(scope, '') || ' '
		|| coalesce(allowed_changes, '') || ' ' || coalesce(verification, '') || ' ' || coalesce(prohibited, '') || ' '
		|| coalesce(data_handling, '') || ' ' || coalesce(known_context, '') || ' ' || coalesce(deliverable, '') || ' '
		|| coalesce(escalation, '')), 'C'))`
	commentVector = `(to_tsvector('english'::regconfig, body))`
	contractText  = `concat_ws(' ', h.goal, h.scope, h.allowed_changes, h.verification, h.prohibited, h.data_handling,
		h.known_context, h.deliverable, h.escalation)`
)

// SearchTasks finds the tasks in one statement: those whose vector or one of whose comments'
// matches the phrase (websearch_to_tsquery: every word), ranked by ts_rank with a comment's rank
// at a tenth, then the one order. The field named is the first that holds any word of the phrase,
// and the snippet is ts_headline's fragment of it.
func (s *Store) SearchTasks(ctx context.Context, q ops.TaskSearchQuery) ([]domain.SearchHit, error) {
	b := &listSQL{}
	phrase := b.arg(q.Phrase)
	b.filter(q.Filter)
	query := `WITH q AS (SELECT websearch_to_tsquery('english', ` + phrase + `) AS q),
qa AS (SELECT q, CASE WHEN q::text = '' THEN q ELSE replace(q::text, ' & ', ' | ')::tsquery END AS a FROM q),
found AS (
	SELECT id FROM tasks, q WHERE ` + taskVector + ` @@ q.q
	UNION SELECT task_id FROM comments, q WHERE ` + commentVector + ` @@ q.q
),
hits AS (
	SELECT tasks.*, ts_rank(` + taskVector + `, q.q) + 0.1 * coalesce((SELECT max(ts_rank(` + commentVector + `, q.q))
		FROM comments WHERE comments.task_id = tasks.id AND ` + commentVector + ` @@ q.q), 0) AS score
	FROM tasks, q WHERE id IN (SELECT id FROM found) AND ` + strings.Join(b.where, " AND ") + `
	ORDER BY score DESC, ` + rankSQL + `, ordinal, number LIMIT ` + b.arg(min(q.Limit, 1<<20)) + `
)
SELECT ` + prefixed("h.", taskColumns) + `,
coalesce((SELECT string_agg(tag, ' ' ORDER BY tag) FROM task_tags WHERE task_id = h.id), '')::text, h.score::float8,
coalesce(m.field, ''), coalesce(ts_headline('english', m.text, qa.a, 'MaxFragments=1, MaxWords=30, MinWords=12'), '')
FROM hits AS h CROSS JOIN qa
LEFT JOIN LATERAL (
	SELECT f.field, f.text FROM (VALUES
		(1, 'title', h.title), (2, 'owner_words', h.owner_words), (3, 'description', h.description),
		(4, 'contract', ` + contractText + `),
		(5, 'comments', (SELECT body FROM comments AS c WHERE c.task_id = h.id AND ` + commentVector + ` @@ qa.a
			ORDER BY c.created_at, c.id LIMIT 1))
	) AS f (n, field, text)
	WHERE f.text IS NOT NULL AND to_tsvector('english', f.text) @@ qa.a ORDER BY f.n LIMIT 1
) AS m ON TRUE
ORDER BY h.score DESC, ` + prefixed("h.", rankSQL) + `, h.ordinal, h.number`
	rows, err := s.handle(ctx).QueryContext(ctx, query, b.args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanHits(rows)
}

func scanHits(rows *sql.Rows) ([]domain.SearchHit, error) {
	out := []domain.SearchHit{}
	for rows.Next() {
		var r sqlcdb.Task
		var tags, snippet string
		var hit domain.SearchHit
		if err := rows.Scan(append(taskTargets(&r), &tags, &hit.Score, &hit.Field, &snippet)...); err != nil {
			return nil, err
		}
		hit.Task = taskOf(r)
		hit.Task.Tags = strings.Fields(tags)
		hit.Snippet = domain.CutSnippet(strings.NewReplacer("<b>", "", "</b>", "").Replace(snippet))
		out = append(out, hit)
	}
	return out, rows.Err()
}

// prefixed qualifies the columns of a list, or the priority of rankSQL, with a table's alias.
func prefixed(alias, sql string) string {
	if sql == rankSQL {
		return strings.Replace(sql, "CASE priority", "CASE "+alias+"priority", 1)
	}
	cols := strings.Split(sql, ",")
	for i, c := range cols {
		cols[i] = alias + strings.TrimSpace(c)
	}
	return strings.Join(cols, ", ")
}
