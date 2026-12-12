package migrations_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// storeFiles are the store's SQL files (internal/store/postgres/schema) in order, read from the
// tree: the files the store's tests apply (TS-3) and the binary embeds.
func storeFiles(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "internal", "store", "postgres", "schema", "*.sql"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no store SQL file found (%v)", err)
	}
	files := make(map[string]string, len(paths))
	for _, p := range paths {
		b, err := os.ReadFile(p) // #nosec G304 -- a file of this tree
		if err != nil {
			t.Fatal(err)
		}
		files[strings.TrimSuffix(filepath.Base(p), ".sql")] = string(b)
	}
	return files
}

// TestMigrateBuildsTheStoreSchema is TS-11 from empty (DOD-S-16): migrate runs every migration on
// an empty database, and the schema it builds holds every object, unchanged, that the store's SQL
// files build when applied in order as the store's tests apply them (docs/01-architecture.md
// section 11: two schemas must be the same one). A store file that migrate does not run, or runs
// differently, is F8-migration-list. Last, every table takes a made-up row, so a table the upgrade
// test could not fill fails here, before a release carries it.
func TestMigrateBuildsTheStoreSchema(t *testing.T) {
	t.Parallel()
	migrated := newDatabase(t, "migrated")
	said := migrate(t, ergon(t), migrated)

	stored := newDatabase(t, "stored")
	pool := open(t, stored)
	files := storeFiles(t)
	names := sortedKeys(files)
	for _, name := range names {
		if _, err := pool.ExecContext(context.Background(), files[name]); err != nil {
			t.Fatalf("store SQL file %s: %v", name, err)
		}
	}

	ran := historyOf(t, migrated)
	for _, name := range names {
		if !hasSuffix(ran, "_store_"+name) {
			t.Errorf("F8-migration-list: no migration ran the store's SQL file %s.sql; migrate said:\n%s", name, said)
		}
	}
	if lost := missing(schemaOf(t, stored), schemaOf(t, migrated)); len(lost) > 0 {
		t.Errorf("F8-migration-list: migrate builds a schema without these objects of the store's SQL files "+
			"(a file missing from the migration list, or run differently):\n%s", strings.Join(lost, "\n"))
	}
	madeUpRows(t, migrated, root)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func hasSuffix(lines []string, suffix string) bool {
	return slices.ContainsFunc(lines, func(l string) bool { return strings.HasSuffix(l, suffix) })
}
