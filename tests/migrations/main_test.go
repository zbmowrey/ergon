package migrations_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.uber.org/goleak"
)

// TestMain runs the tests with a scratch folder for the binaries, then fails the package when a
// test left a goroutine running (03#6 T6).
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(withScratch{m})
}

// withScratch is the test run wrapped in run's set-up and tear-down.
type withScratch struct{ m *testing.M }

// Run runs the tests between making and removing the scratch folder.
func (w withScratch) Run() int { return run(w.m) }

var (
	// server is DATABASE_URL: each test makes its databases beside its database.
	server *url.URL
	// scratch holds the binaries the tests build.
	scratch string
	// root is the module's root, two levels above this package.
	root string
)

func run(m *testing.M) int {
	raw := os.Getenv("DATABASE_URL")
	if raw == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is not set: TS-11 needs PostgreSQL (see CONTRIBUTING.md)")
		return 1
	}
	var err error
	if server, err = url.Parse(raw); err != nil {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is not a URL:", err)
		return 1
	}
	if root, err = filepath.Abs(filepath.Join("..", "..")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if scratch, err = os.MkdirTemp("", "ergon-ts11-"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	return m.Run()
}

var (
	buildOnce sync.Once
	built     string
	errBuild  error
)

// ergon returns the binary built from this tree, building it once per run.
func ergon(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() { built, errBuild = build(root, filepath.Join(scratch, "ergon")) })
	if errBuild != nil {
		t.Fatal(errBuild)
	}
	return built
}

// build runs go build in src and returns the binary's path.
func build(src, out string) (string, error) {
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, ".") // #nosec G204 -- fixed arguments; out is a path in this run's scratch folder
	cmd.Dir = src
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build in %s: %w\n%s", src, err, b)
	}
	return out, nil
}

// migrate runs bin's migrate command on the database at dbURL, as the deploy's migrate step does
// (docs/10-hosting-and-deploy.md), and returns what it printed.
func migrate(t *testing.T, bin, dbURL string) string {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "migrate", "--force") // #nosec G204 -- a binary this run built
	cmd.Env = append(os.Environ(),
		"DATABASE_URL="+dbURL,
		"APP_ENV=testing",
		"APP_KEY=base64:"+base64.StdEncoding.EncodeToString(key),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s migrate --force: %v\n%s", bin, err, out)
	}
	return string(out)
}

// newDatabase makes an empty database for this test, dropped when the test ends, and returns its
// URL.
func newDatabase(t *testing.T, purpose string) string {
	t.Helper()
	name := "ergon_ts11_" + purpose + "_" + randomSuffix()
	admin := open(t, databaseURL("postgres"))
	if _, err := admin.ExecContext(context.Background(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)") })
	return databaseURL(name)
}

// open returns a pool on the database at dbURL, closed when the test ends.
func open(t *testing.T, dbURL string) *sql.DB {
	t.Helper()
	conn, err := db.Open(db.Config{URL: dbURL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn.Pool()
}

// query returns the one text column of every row of q, sorted.
func query(t *testing.T, pool *sql.DB, q string) []string {
	t.Helper()
	rows, err := pool.QueryContext(context.Background(), q)
	if err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func databaseURL(name string) string {
	u := *server
	u.Path = "/" + name
	return u.String()
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
