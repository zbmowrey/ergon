# shellcheck shell=bash
# shellcheck disable=SC2154 # sourced by controls.sh: t, here and fail are its variables
# Canaries for the migration file checks of W2-07 (09#4 F8, G8; just migration-files): a scratch
# repository with one release, v0.0.1, of a store SQL file and a framework migration. A good new file
# passes; a locking statement, an edited or removed released file and a new file numbered before the
# release are each refused by name; a release that is not there is "scan failed".
f8="$t/f8"
mkdir -p "$f8/repo/internal/store/postgres/schema" "$f8/repo/database/migrations"
printf 'CREATE TABLE a (\n    id uuid PRIMARY KEY,\n    made text NOT NULL\n);\n' >"$f8/repo/internal/store/postgres/schema/0001_a.sql"
printf 'package migrations\n\n// All lists the migrations.\nvar All = 1\n' >"$f8/repo/database/migrations/migrations.go"
printf 'package migrations\n\nconst created = 1\n' >"$f8/repo/database/migrations/0001_01_01_000000_create_a.go"
f8git() { git -C "$1" -c user.name=canary -c user.email=canary@example.com -c commit.gpgSign=false -c tag.gpgSign=false "${@:2}"; }
f8git "$f8/repo" init --quiet
f8git "$f8/repo" add -A
f8git "$f8/repo" commit --quiet -m release
f8git "$f8/repo" tag v0.0.1
# f8case <name>: a copy of the released repository to change.
f8case() {
  cp -R "$f8/repo" "$f8/$1"
  echo "$f8/$1"
}
d="$(f8case good)"
printf "SET LOCAL lock_timeout = '5s';\nSET LOCAL statement_timeout = '60s';\nCREATE TABLE b (\n    id uuid PRIMARY KEY,\n    a_id uuid NOT NULL REFERENCES a (id)\n);\n" >"$d/internal/store/postgres/schema/0002_b.sql"
printf 'package migrations\n\n// All lists the migrations.\nvar All = 2\n' >"$d/database/migrations/migrations.go"
expect F8-migration-files good 0 '' -- just migration-files "$d" v0.0.1
d="$(f8case lock)"
printf 'CREATE INDEX a_made ON a (made);\n' >"$d/internal/store/postgres/schema/0002_b.sql"
expect F8-squawk bad 1 'require-concurrent-index-creation' -- just migration-files "$d" v0.0.1
d="$(f8case edited)"
printf -- '-- an edit\n' >>"$d/internal/store/postgres/schema/0001_a.sql"
expect F8-released-edited bad 1 'F8-released-edited: internal/store/postgres/schema/0001_a\.sql' -- just migration-files "$d" v0.0.1
d="$(f8case removed)"
rm "$d/database/migrations/0001_01_01_000000_create_a.go"
expect F8-released-removed bad 1 'F8-released-removed: database/migrations/0001_01_01_000000_create_a\.go' -- just migration-files "$d" v0.0.1
d="$(f8case order)"
printf "SET LOCAL lock_timeout = '5s';\nCREATE TABLE early (id uuid PRIMARY KEY);\n" >"$d/internal/store/postgres/schema/0000_early.sql"
expect F8-new-file-order bad 1 'F8-new-file-order: internal/store/postgres/schema/0000_early\.sql' -- just migration-files "$d" v0.0.1
expect F8-migration-files unreadable 2 'scan failed \(cannot read release v9\.9\.9' -- just migration-files "$f8/repo" v9.9.9
