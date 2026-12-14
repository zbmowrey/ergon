# shellcheck shell=bash
# shellcheck disable=SC2154,SC2034 # sourced by controls.sh: t, here and fail are its variables
# Canaries for the migration file checks of W2-07 (09#4 F8, G8; just migration-files): a scratch
# repository with one release, v0.0.1, of a store SQL file and a framework migration. A good new file
# passes; a locking statement, an edited or removed released file and a new file numbered before the
# release are each refused by name; a release that is not there is "scan failed". last-release.sh
# keeps HEAD^1 in a shallow checkout whose HEAD is the release. Then TS-11's
# schema comparison refuses a store SQL file missing from the migration list.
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

# --- F8-last-release: tools/migrations/last-release.sh in a checkout like ci.yml's (two commits, no
# tags). On the push of a release merge the newest tag names HEAD itself; naming it must keep HEAD^1,
# the base of testframe coverage and the floor guards (a shallow fetch of HEAD cut it off on v0.10.0's
# merge). A lightweight and an annotated tag on HEAD, and an older release, fetched alone. ---
lr="$t/last-release"
mkdir -p "$lr/origin"
f8git "$lr/origin" init --quiet
for n in 1 2 3; do
  echo "$n" >"$lr/origin/f"
  f8git "$lr/origin" add f
  f8git "$lr/origin" commit --quiet -m "c$n"
done
f8git "$lr/origin" tag v0.0.1 HEAD~2
f8git "$lr/origin" tag v0.0.2 HEAD
f8git "$lr/origin" tag -a -m release v0.0.3 HEAD
# lrcase <case> <tag> [ERGON_LAST_RELEASE]: in a fresh two-commit clone, last-release.sh prints <tag>,
# the tag names the commit origin tags, and HEAD^1 is still a commit.
lrcase() {
  local d="$lr/$1" want="$2" got
  git clone --quiet --depth=2 --no-tags "file://$lr/origin" "$d" || return 2
  got="$(ERGON_LAST_RELEASE="${3:-}" bash "$here/tools/migrations/last-release.sh" "$d")" || return 2
  if [ "$got" != "$want" ]; then
    echo "last-release printed $got, want $want"
    return 1
  fi
  if [ "$(git -C "$d" rev-parse "$want^{commit}")" != "$(git -C "$lr/origin" rev-parse "$want^{commit}")" ]; then
    echo "$want names another commit"
    return 1
  fi
  if ! git -C "$d" rev-parse --verify --quiet "HEAD^1" >/dev/null; then
    echo "HEAD^1 is gone after naming $want"
    return 1
  fi
  echo "$want found; HEAD^1 kept"
}
expect F8-last-release-annotated-head good 0 '' -- lrcase annotated v0.0.3
expect F8-last-release-lightweight-head good 0 '' -- lrcase lightweight v0.0.2 v0.0.2
expect F8-last-release-older good 0 '' -- lrcase older v0.0.1 v0.0.1

# --- F8-migration-list (TS-11): a copy of the tree whose migration list skips the store's last SQL
# file must fail TestMigrateBuildsTheStoreSchema by name; the tree itself passes. Without
# DATABASE_URL, PostgreSQL is started in docker from the image ci.yml's check job uses. ---
f8pg=""
if [ -z "${DATABASE_URL:-}" ]; then
  f8img="$(sed -n 's/^ *image: \(postgres:.*\)$/\1/p' .github/workflows/ci.yml | head -1)"
  if f8pg="$(docker run -d --rm -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=ergon -p 127.0.0.1::5432 "$f8img")"; then
    for _ in $(seq 60); do
      docker exec "$f8pg" pg_isready -q -U postgres -h 127.0.0.1 && break
      sleep 1
    done
    f8port="$(docker port "$f8pg" 5432/tcp | head -1)"
    export DATABASE_URL="postgres://postgres@127.0.0.1:${f8port##*:}/ergon"
  else
    echo "FAIL  F8-migration-list: could not start PostgreSQL ($f8img) in docker"
    fail=1
  fi
fi
f8src="$t/f8-list"
mkdir -p "$f8src"
f8ref="$(git stash create)"
git archive "${f8ref:-HEAD}" | tar -x -C "$f8src"
sed -i.bak 's/range postgres\.Schema() {/range postgres.Schema()[:len(postgres.Schema())-1] {/' "$f8src/bootstrap/store.go"
if cmp -s "$f8src/bootstrap/store.go" "$f8src/bootstrap/store.go.bak"; then
  echo "FAIL  F8-migration-list: the plant did not apply to bootstrap/store.go"
  fail=1
fi
rm -f "$f8src/bootstrap/store.go.bak"
f8run='^TestMigrateBuildsTheStoreSchema$'
expect F8-migration-list bad 1 'F8-migration-list: no migration ran the store.s SQL file' -- in_dir "$f8src" go test -count=1 -run "$f8run" ./tests/migrations
expect F8-migration-list good 0 '' -- go test -count=1 -run "$f8run" ./tests/migrations
[ -z "$f8pg" ] || docker stop "$f8pg" >/dev/null
