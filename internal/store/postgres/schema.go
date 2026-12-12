package postgres

import (
	"embed"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed schema/*.sql
var schemaFiles embed.FS

// SchemaFile is one numbered DDL file of the store (SP-5). Files are forward-only and never
// edited after a release; the shell lists each one as one migration.
type SchemaFile struct {
	Name string // the file name without .sql, such as 0001_probe
	SQL  string
}

// Schema returns the store's DDL files in order. The store's tests apply the same files to a
// scratch schema, so both build one schema (TS-11 compares them).
func Schema() []SchemaFile {
	entries, err := fs.Glob(schemaFiles, "schema/*.sql")
	if err != nil {
		panic(err) // the pattern is a constant
	}
	sort.Strings(entries)
	out := make([]SchemaFile, 0, len(entries))
	for _, e := range entries {
		b, err := schemaFiles.ReadFile(e)
		if err != nil {
			panic(err) // embedded at build time
		}
		out = append(out, SchemaFile{Name: strings.TrimSuffix(path.Base(e), ".sql"), SQL: string(b)})
	}
	return out
}
