package bootstrap

import (
	"context"

	"go.laravel.com/db"

	"github.com/zbmowrey/ergon/database/migrations"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// allMigrations is the one migration history (SP-5): the framework's tables by helper, then
// each of the store's SQL files as one migration, in order. The SQL is sent as written.
func allMigrations() []db.Migration {
	out := append([]db.Migration(nil), migrations.All...)
	for _, f := range postgres.Schema() {
		out = append(out, db.Migration{
			Name: "2026_12_12_000000_store_" + f.Name,
			Run: func(ctx context.Context) error {
				_, err := db.From(ctx).ExecContext(ctx, f.SQL)
				return err
			},
		})
	}
	return out
}
