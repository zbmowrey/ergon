package migrations

import "go.laravel.com/db"

// All lists the migrations the application runs, in order.
var All = []db.Migration{ //nolint:gochecknoglobals // framework registry the Laravel Go scaffold reads at startup; never written after init
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_13_000000_tie_users_to_actors", Run: tieUsersToActors},
}
