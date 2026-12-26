package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // the driver, in tests only (role map)
	"go.uber.org/goleak"

	"github.com/zbmowrey/ergon/internal/store/postgres"
	"github.com/zbmowrey/ergon/internal/store/storetest"
)

// TestPostgresStorePassesTheContract is TS-3: the store, its own pool and a plain database/sql
// transaction against real PostgreSQL, one fresh schema per case, built from the store's SQL
// files. No framework.
func TestPostgresStorePassesTheContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Subject {
		pool := scratchDatabase(t)
		unit := postgres.TxUnit{DB: pool}
		store := postgres.New(unit.Handle)
		return storetest.Subject{
			Unit:  unit,
			Tasks: store, Actors: store, Lanes: store, Tags: store, Attachments: store, Blobs: store, Links: store, Comments: store, Attempts: store, Questions: store, Queue: store, Events: store, Idempotency: store, Settings: store,
			Credentials: store, Views: store, Runs: store, Passkeys: store,
		}
	})
}

// scratchDB is one database for this test binary, made beside DATABASE_URL's database (which
// need not exist: the framework's tests use copies of it) and dropped when the tests end. Its
// commits do not wait for the disk (synchronous_commit off): no test here crashes the server, and
// nothing else about a commit changes, neither its locks nor what other connections see.
var scratchDB string

// TestMain runs the tests inside the scratch database's set-up and tear-down, and then fails the
// package when a test left a goroutine running (03#6 T6), once the scratch pool is closed.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(withScratchDB{m})
}

// withScratchDB is the test run wrapped in run's set-up and tear-down.
type withScratchDB struct{ m *testing.M }

// Run runs the tests between creating and dropping the scratch database.
func (w withScratchDB) Run() int { return run(w.m) }

func run(m *testing.M) int {
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is not set: the store's tests need PostgreSQL (see CONTRIBUTING.md)")
		return 1
	}
	admin, err := sql.Open("pgx", withDatabase(base, "postgres"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = admin.Close() }()
	ctx := context.Background()
	for range 1 + cap(databases) {
		name := "ergon_storetest_" + randomSuffix()
		if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
			fmt.Fprintln(os.Stderr, "create a scratch database:", err)
			return 1
		}
		defer func() { _, _ = admin.ExecContext(ctx, "DROP DATABASE "+name+" WITH (FORCE)") }()
		db := withParam(withDatabase(base, name), "synchronous_commit", "off")
		if scratchDB == "" {
			scratchDB = db
		} else {
			databases <- db
		}
	}
	return m.Run()
}

// scratchSchema creates an empty schema in the scratch database, applies postgres.Schema() to
// it and returns a pool whose connections use it.
func scratchSchema(t *testing.T) *sql.DB {
	t.Helper()
	return schemaIn(t, scratchDB)
}

// schemaIn creates an empty schema in the database at dbURL, applies postgres.Schema() to it and
// returns a pool whose connections use it.
func schemaIn(t *testing.T, dbURL string) *sql.DB {
	t.Helper()
	ctx := context.Background()
	schema := "case_" + randomSuffix()
	admin, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	if _, cerr := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); cerr != nil {
		t.Fatalf("create schema: %v", cerr)
	}
	pool, err := sql.Open("pgx", withParam(dbURL, "search_path", schema))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	tx, err := pool.BeginTx(ctx, nil) // one commit for all the files, not one for each
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range postgres.Schema() {
		if _, err := tx.ExecContext(ctx, f.SQL); err != nil {
			t.Fatalf("schema file %s: %v", f.Name, errors.Join(err, tx.Rollback()))
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return pool
}

// databases holds the databases no parallel test is using. There are four however many cores there
// are, so that these tests take few of the server's connections beside TestNoTaskIsHandedOutTwice.
var databases = make(chan string, 4)

// scratchDatabase is scratchSchema for a test that runs in parallel: in a database no other running
// test uses, since the store's advisory locks are the whole database's and would make such tests wait
// for each other. The next test takes the database over, as each drop costs a checkpoint. When
// ERGON_STORE_TEMPLATE names a database, it returns a pool on a new copy of that database instead:
// TS-11 (tests/migrations) runs the contract suite so on the last release's database migrated
// forward (DOD-R-5).
func scratchDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db := <-databases                     // for a copy too: it bounds the connections
	t.Cleanup(func() { databases <- db }) // after the test's connections are closed
	if template := os.Getenv("ERGON_STORE_TEMPLATE"); template != "" {
		return copyOfDatabase(t, template)
	}
	return schemaIn(t, db)
}

// copyOfDatabase makes a database from template, dropped when the test ends, and returns a pool on
// it.
func copyOfDatabase(t *testing.T, template string) *sql.DB {
	t.Helper()
	ctx := context.Background()
	base := os.Getenv("DATABASE_URL")
	admin, err := sql.Open("pgx", withDatabase(base, "postgres"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := "case_" + randomSuffix()
	//nolint:gosec // G701: the template is a database name TS-11 made; this runs on a scratch server only
	if _, cerr := admin.ExecContext(ctx, "CREATE DATABASE "+name+" TEMPLATE "+template); cerr != nil {
		t.Fatalf("copy database %s: %v", template, cerr)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(ctx, "DROP DATABASE "+name+" WITH (FORCE)") })
	pool, err := sql.Open("pgx", withParam(withDatabase(base, name), "synchronous_commit", "off"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func withDatabase(raw, name string) string {
	u, err := url.Parse(raw)
	if err != nil {
		panic(fmt.Sprintf("DATABASE_URL is not a URL: %v", err))
	}
	u.Path = "/" + name
	return u.String()
}

func withParam(raw, key, value string) string {
	u, err := url.Parse(raw)
	if err != nil {
		panic(fmt.Sprintf("DATABASE_URL is not a URL: %v", err))
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}
