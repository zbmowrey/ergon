package migrations_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// madeUpRows writes a made-up row into every empty table of the database at dbURL but the
// migrations table, parents before children. A table with a file
// tests/migrations/testdata/rows/<table>.sql in tree gets that file's rows instead, for a table
// whose checks the made-up values cannot meet. tree is the source the database's schema came from,
// so the last release brings rows that fit its own schema.
func madeUpRows(t *testing.T, dbURL, tree string) {
	t.Helper()
	pool := open(t, dbURL)
	tables := parentsFirst(t, pool)
	t.Logf("made-up rows for %d tables: %s", len(tables), strings.Join(tables, ", "))
	for _, table := range tables {
		if err := fill(pool, table, filepath.Join(tree, "tests", "migrations", "testdata", "rows", table+".sql")); err != nil {
			t.Fatalf("TS-11: no made-up row for table %s: %v (write the row in tests/migrations/testdata/rows/%s.sql)", table, err, table)
		}
	}
}

// parentsFirst returns the tables of the public schema but migrations, each after the tables its
// foreign keys name.
func parentsFirst(t *testing.T, pool *sql.DB) []string {
	t.Helper()
	tables := query(t, pool, `SELECT relname FROM pg_class
		WHERE relnamespace = 'public'::regnamespace AND relkind IN ('r', 'p') AND NOT relispartition AND relname <> 'migrations'`)
	parents := map[string][]string{}
	for _, edge := range query(t, pool, `SELECT c.relname || ' ' || p.relname FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid JOIN pg_class p ON p.oid = con.confrelid
		WHERE con.contype = 'f' AND con.connamespace = 'public'::regnamespace AND con.conrelid <> con.confrelid`) {
		child, parent, _ := strings.Cut(edge, " ")
		parents[child] = append(parents[child], parent)
	}
	var order []string
	done := map[string]bool{}
	var visit func(string)
	visit = func(table string) {
		if done[table] {
			return
		}
		done[table] = true
		for _, p := range parents[table] {
			visit(p)
		}
		order = append(order, table)
	}
	for _, table := range tables {
		visit(table)
	}
	return order
}

// column is what fill needs to know of one column it must give a value.
type column struct {
	name, typ, typname, category string
	notNull                      bool
	parent                       string // a query for the parent row's value, for a foreign key column
	allowed                      string // the first value a one-column IN (...) check allows
}

// columnsQuery lists the columns of table $1 that have no default and are not generated.
const columnsQuery = `SELECT a.attname, format_type(a.atttypid, a.atttypmod), t.typname, t.typcategory, a.attnotnull,
	coalesce((SELECT format('(SELECT %I FROM %I LIMIT 1)', pa.attname, p.relname)
		FROM pg_constraint con JOIN pg_class p ON p.oid = con.confrelid
		JOIN pg_attribute pa ON pa.attrelid = con.confrelid AND pa.attnum = con.confkey[array_position(con.conkey, a.attnum)]
		WHERE con.conrelid = a.attrelid AND con.contype = 'f' AND a.attnum = ANY (con.conkey)
		LIMIT 1), ''),
	coalesce((SELECT substring(pg_get_constraintdef(con.oid) FROM '= ANY \(ARRAY\[''((?:[^'']|'''')*)''')
		FROM pg_constraint con
		WHERE con.conrelid = a.attrelid AND con.contype = 'c' AND con.conkey = ARRAY[a.attnum]
		LIMIT 1), '')
	FROM pg_attribute a
	JOIN pg_type t ON t.oid = a.atttypid
	LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
	WHERE a.attrelid = $1::regclass AND a.attnum > 0 AND NOT a.attisdropped
		AND a.attgenerated = '' AND a.attidentity = '' AND d.adbin IS NULL
	ORDER BY a.attnum`

// fill writes the made-up row of table, or runs the rows file when there is one. A table that
// already holds a row (one its migration wrote) is left as it is.
func fill(pool *sql.DB, table, rowsFile string) error {
	ctx := context.Background()
	var full bool
	if err := pool.QueryRowContext(ctx, fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %q)", table)).Scan(&full); err != nil || full {
		return err
	}
	if b, err := os.ReadFile(rowsFile); err == nil { // #nosec G304 G703 -- a file of the tree under test
		_, err = pool.ExecContext(ctx, string(b)) //nolint:gosec // G701: SQL rows of the tree under test, into a scratch database
		return err
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	rows, err := pool.QueryContext(ctx, columnsQuery, table)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var names, values []string
	for rows.Next() {
		var c column
		if err := rows.Scan(&c.name, &c.typ, &c.typname, &c.category, &c.notNull, &c.parent, &c.allowed); err != nil {
			return err
		}
		v, ok := madeUp(c)
		if !ok {
			return fmt.Errorf("no made-up value of type %s for column %s", c.typ, c.name)
		}
		names, values = append(names, fmt.Sprintf("%q", c.name)), append(values, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	insert := fmt.Sprintf("INSERT INTO %q DEFAULT VALUES", table) // #nosec G201 -- names from the catalogue, quoted
	if len(names) > 0 {
		insert = fmt.Sprintf("INSERT INTO %q (%s) VALUES (%s)", table, strings.Join(names, ", "), strings.Join(values, ", "))
	}
	if _, err := pool.ExecContext(ctx, insert); err != nil {
		return fmt.Errorf("%w\n%s", err, insert)
	}
	return nil
}

// madeUp returns an SQL expression for a value of column c, or false when it knows none. A column
// that may be null is null: the row exists, and checks that tie optional columns together hold.
func madeUp(c column) (string, bool) {
	switch {
	case !c.notNull:
		return "NULL", true
	case c.parent != "":
		return c.parent, true
	case c.allowed != "":
		return "'" + c.allowed + "'::" + c.typ, true
	}
	switch c.typname {
	case "uuid":
		return "gen_random_uuid()", true
	case "bytea":
		return "decode(repeat('ab', 32), 'hex')", true
	case "json", "jsonb":
		return "'{}'::" + c.typ, true
	case "tsvector":
		return "''::tsvector", true
	}
	if v, ok := byCategory[c.category]; ok {
		return v + "::" + c.typ, true
	}
	return "", false
}

// byCategory is a value for each type category of pg_type that has one plain value for all its
// types: string, numeric, boolean, date and time, time span, array, network address.
var byCategory = map[string]string{
	"S": "'x'",
	"N": "1",
	"B": "true",
	"D": "now()",
	"T": "'1 hour'",
	"A": "'{}'",
	"I": "'127.0.0.1'",
}
