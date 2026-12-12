package migrations_test

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLastReleaseUpgrades is TS-11's upgrade (DOD-R-5): the last release's own binary migrates an
// empty database, and a copy of it gets a made-up row in every table; this tree's migrate then
// upgrades both. Each must end with the schema and the migration history of a database this tree
// builds from empty, and the store's contract suite (TS-3) must pass on copies of the upgraded one.
// ERGON_LAST_RELEASE_DIR is the release's tree, which just test unpacks
// (tools/migrations/last-release.sh).
func TestLastReleaseUpgrades(t *testing.T) {
	t.Parallel()
	tree := os.Getenv("ERGON_LAST_RELEASE_DIR")
	if tree == "" {
		t.Fatal("ERGON_LAST_RELEASE_DIR is not set: run TS-11 through just test, which unpacks the last release")
	}
	last, err := build(tree, filepath.Join(scratch, "ergon-last-release"))
	if err != nil {
		t.Fatal(err)
	}
	fresh := newDatabase(t, "fresh")
	migrate(t, ergon(t), fresh)
	upgraded := newDatabase(t, "upgraded")
	migrate(t, last, upgraded)
	filled := copyOf(t, upgraded, "filled")
	madeUpRows(t, filled, tree)

	wantSchema, wantHistory := schemaOf(t, fresh), historyOf(t, fresh)
	for _, dbURL := range []string{upgraded, filled} {
		migrate(t, ergon(t), dbURL)
		sameLines(t, "schema", wantSchema, schemaOf(t, dbURL))
		sameLines(t, "migration history", wantHistory, historyOf(t, dbURL))
	}
	contract(t, upgraded)
}

// sameLines fails the test, naming the lines on each side, when an upgraded database's lines
// differ from a new database's.
func sameLines(t *testing.T, what string, fresh, upgraded []string) {
	t.Helper()
	onlyFresh, onlyUpgraded := missing(fresh, upgraded), missing(upgraded, fresh)
	if len(onlyFresh)+len(onlyUpgraded) > 0 {
		t.Errorf("TS-11-upgrade: the %s of the last release's database migrated forward differs from a new database's.\n"+
			"Only in the new one:\n%s\nOnly in the upgraded one:\n%s", what, strings.Join(onlyFresh, "\n"), strings.Join(onlyUpgraded, "\n"))
	}
}

// copyOf makes a new database from the one at dbURL, which no session may be using, and returns
// its URL.
func copyOf(t *testing.T, dbURL, purpose string) string {
	t.Helper()
	copied := newDatabase(t, purpose)
	admin := open(t, databaseURL("postgres"))
	if _, err := admin.ExecContext(t.Context(), "DROP DATABASE "+nameOf(t, copied)); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+nameOf(t, copied)+" TEMPLATE "+nameOf(t, dbURL)); err != nil {
		t.Fatalf("copy %s: %v", nameOf(t, dbURL), err)
	}
	return copied
}

// contract runs the store's contract suite (TS-3, internal/store/postgres) with
// ERGON_STORE_TEMPLATE naming the database at dbURL: each of its cases gets a copy of it.
func contract(t *testing.T, dbURL string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-run", "^TestPostgresStorePassesTheContract$", "./internal/store/postgres")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "ERGON_STORE_TEMPLATE="+nameOf(t, dbURL))
	out, err := cmd.CombinedOutput()
	t.Logf("TS-3 on copies of the upgraded database: %s", strings.TrimSpace(string(out)))
	if err != nil {
		t.Errorf("TS-11-upgrade: the store's contract suite (TS-3) fails on the last release's database migrated forward: %v\n%s", err, out)
	}
}

func nameOf(t *testing.T, dbURL string) string {
	t.Helper()
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(u.Path, "/")
}
