package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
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
		pool := scratchSchema(t)
		unit := postgres.TxUnit{DB: pool}
		store := postgres.New(unit.Handle)
		return storetest.Subject{
			Probes: store, Files: store, Blobs: store, Unit: unit,
			Tasks: store, Events: store, Idempotency: store, Settings: store,
		}
	})
}

// scratchDB is one database for this test binary, made beside DATABASE_URL's database (which
// need not exist: the framework's tests use copies of it) and dropped when the tests end.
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
	name := "ergon_storetest_" + randomSuffix()
	ctx := context.Background()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		fmt.Fprintln(os.Stderr, "create the scratch database:", err)
		return 1
	}
	defer func() { _, _ = admin.ExecContext(ctx, "DROP DATABASE "+name+" WITH (FORCE)") }()
	scratchDB = withDatabase(base, name)
	return m.Run()
}

// scratchSchema creates an empty schema in the scratch database, applies postgres.Schema() to
// it and returns a pool whose connections use it.
func scratchSchema(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	schema := "case_" + randomSuffix()
	admin, err := sql.Open("pgx", scratchDB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	if _, cerr := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); cerr != nil {
		t.Fatalf("create schema: %v", cerr)
	}
	pool, err := sql.Open("pgx", withParam(scratchDB, "search_path", schema))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	for _, f := range postgres.Schema() {
		if _, err := pool.ExecContext(ctx, f.SQL); err != nil {
			t.Fatalf("schema file %s: %v", f.Name, err)
		}
	}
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
