package migrations_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

// catalogue lists every object of the public schema, one line each: "<kind> <name>: <definition>".
// Two databases whose lines are equal have one schema. Values (rows, a sequence's position) are
// not read.
var catalogue = []string{
	// Tables, views and sequences: kind, persistence, storage options, row security.
	`SELECT format('relation %s: kind %s, persistence %s, options %s, row security %s',
		c.relname, c.relkind, c.relpersistence, coalesce(array_to_string(c.reloptions, ','), ''), c.relrowsecurity)
		FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'v', 'm', 'S', 'f')`,
	// Columns in order: type, null rule, default or generation, identity, storage, collation.
	`SELECT format('column %s.%s: #%s %s%s%s%s%s, storage %s%s',
		c.relname, a.attname, row_number() OVER (PARTITION BY c.oid ORDER BY a.attnum),
		format_type(a.atttypid, a.atttypmod),
		CASE WHEN a.attnotnull THEN ' not null' ELSE '' END,
		coalesce(' default ' || pg_get_expr(d.adbin, d.adrelid), ''),
		CASE a.attidentity WHEN 'a' THEN ' identity always' WHEN 'd' THEN ' identity by default' ELSE '' END,
		CASE a.attgenerated WHEN 's' THEN ' generated stored' WHEN 'v' THEN ' generated virtual' ELSE '' END,
		a.attstorage, coalesce(' collate ' || co.collname, ''))
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		LEFT JOIN pg_collation co ON co.oid = a.attcollation AND co.collname <> 'default'
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
		AND a.attnum > 0 AND NOT a.attisdropped`,
	// Constraints of tables and domains.
	`SELECT format('constraint %s.%s: %s',
		coalesce(r.relname, format_type(con.contypid, NULL)), con.conname, pg_get_constraintdef(con.oid))
		FROM pg_constraint con
		LEFT JOIN pg_class r ON r.oid = con.conrelid
		WHERE con.connamespace = 'public'::regnamespace`,
	// Indexes.
	`SELECT format('index %s: %s', i.relname, pg_get_indexdef(i.oid))
		FROM pg_index x
		JOIN pg_class i ON i.oid = x.indexrelid
		WHERE i.relnamespace = 'public'::regnamespace`,
	// Triggers but the ones PostgreSQL makes for constraints.
	`SELECT format('trigger %s.%s: %s', c.relname, tg.tgname, pg_get_triggerdef(tg.oid))
		FROM pg_trigger tg
		JOIN pg_class c ON c.oid = tg.tgrelid
		WHERE c.relnamespace = 'public'::regnamespace AND NOT tg.tgisinternal`,
	// Functions and procedures that no extension owns.
	`SELECT format('function %s: %s', p.oid::regprocedure, pg_get_functiondef(p.oid))
		FROM pg_proc p
		WHERE p.pronamespace = 'public'::regnamespace AND p.prokind IN ('f', 'p')
		AND NOT EXISTS (SELECT 1 FROM pg_depend dep WHERE dep.objid = p.oid AND dep.deptype = 'e')`,
	// Sequences' settings.
	`SELECT format('sequence %s: %s from %s by %s, %s to %s, cache %s, cycle %s',
		sequencename, data_type, start_value, increment_by, min_value, max_value, cache_size, cycle)
		FROM pg_sequences
		WHERE schemaname = 'public'`,
	// Enum types with their labels in order.
	`SELECT format('enum %s: %s', t.typname, string_agg(e.enumlabel, ', ' ORDER BY e.enumsortorder))
		FROM pg_type t
		JOIN pg_enum e ON e.enumtypid = t.oid
		WHERE t.typnamespace = 'public'::regnamespace
		GROUP BY t.typname`,
	// Domains: base type, null rule, default.
	`SELECT format('domain %s: %s%s%s', t.typname, format_type(t.typbasetype, t.typtypmod),
		CASE WHEN t.typnotnull THEN ' not null' ELSE '' END, coalesce(' default ' || t.typdefault, ''))
		FROM pg_type t
		WHERE t.typnamespace = 'public'::regnamespace AND t.typtype = 'd'`,
	// Views' queries.
	`SELECT format('view %s: %s', c.relname, pg_get_viewdef(c.oid))
		FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('v', 'm')`,
	// Row security policies.
	`SELECT format('policy %s.%s: %s %s to %s using %s check %s',
		tablename, policyname, permissive, cmd, roles, coalesce(qual, ''), coalesce(with_check, ''))
		FROM pg_policies
		WHERE schemaname = 'public'`,
	// Extensions.
	`SELECT format('extension %s', extname) FROM pg_extension`,
}

// schemaOf returns the catalogue lines of the database at dbURL, sorted.
func schemaOf(t *testing.T, dbURL string) []string {
	t.Helper()
	return lines(t, dbURL, catalogue...)
}

// historyOf returns the migrations the database at dbURL has run, sorted.
func historyOf(t *testing.T, dbURL string) []string {
	t.Helper()
	return lines(t, dbURL, "SELECT migration FROM migrations")
}

// lines runs each query's one text column on the database at dbURL and returns every row, sorted.
// Its pool is closed before it returns, so the database can be copied as a template.
func lines(t *testing.T, dbURL string, queries ...string) []string {
	t.Helper()
	conn, err := db.Open(db.Config{URL: dbURL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var out []string
	for _, q := range queries {
		out = append(out, query(t, conn.Pool(), q)...)
	}
	slices.Sort(out)
	return out
}

// missing returns the lines of want that got lacks, in order.
func missing(want, got []string) []string {
	var out []string
	for _, line := range want {
		if _, found := slices.BinarySearch(got, line); !found {
			out = append(out, line)
		}
	}
	return out
}
