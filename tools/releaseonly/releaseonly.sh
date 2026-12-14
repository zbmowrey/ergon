#!/usr/bin/env bash
# Decision RO-a (docs/09-repo-guard-rails.md section 5): is this run release-please's pull request,
# changing nothing but the files release-please writes? ci.yml's `check` job asks, and on "true"
# it runs `just release-check` (every check that reads those files) in place of `just check`: the
# code is main's, which passed `check` on its own pull request and on the push to main. That rests
# on the main ruleset: required checks with the up-to-date rule, and no bypass.
#
#   releaseonly.sh [base]    print "true" or "false" (base: HEAD^1, the base branch of the merge commit)
#
# "true" needs all of: the event is a pull request; its author is the release App (a login the
# pull request's content cannot set); its branch is release-please's, in this repository and not a
# fork; the change is not empty; and
# every changed path is on the list below, modified in place as an ordinary file (no add, delete,
# rename, symlink or mode change). Anything else is "false", with the reason on stderr, and the
# full check runs. Exit 0: answered. 2: could not judge (the step fails; it never reads as "true").
# The author comes from ERGON_PR_AUTHOR and the head repository from ERGON_PR_HEAD_REPO (ci.yml sets
# both from the event); the event, the branch and this repository from the runner's own variables.
# Written for bash 3.2 (macOS) too.
set -uo pipefail

author='ergon-release-bot[bot]'
branch='release-please--branches--main--components--ergon'
# The whole list: release-please-config.json has release-type go and no extra-files, so a release
# changes these two files and no other.
allowed='CHANGELOG\.md|\.release-please-manifest\.json'

no() {
  echo "release-only: $1; the full check runs" >&2
  echo false
  exit 0
}

[ "${GITHUB_EVENT_NAME:-}" = pull_request ] || no "event '${GITHUB_EVENT_NAME:-}' is not a pull request"
[ "${ERGON_PR_AUTHOR:-}" = "$author" ] || no "the author is not $author"
[ -n "${GITHUB_REPOSITORY:-}" ] && [ "${ERGON_PR_HEAD_REPO:-}" = "$GITHUB_REPOSITORY" ] || no "the branch is not in this repository"
[ "${GITHUB_HEAD_REF:-}" = "$branch" ] || no "the branch is not $branch"

base="${1:-HEAD^1}"
git rev-parse --verify --quiet "$base^{commit}" >/dev/null || {
  echo "release-only: scan failed (base $base is not a commit here; fetch more history)" >&2
  exit 2
}
raw="$(git -c core.quotePath=true diff --raw --no-renames --no-abbrev "$base" HEAD)" || {
  echo "release-only: scan failed (git diff could not run)" >&2
  exit 2
}
[ -n "$raw" ] || no "the change is empty"
tab="$(printf '\t')"
# grep -v: exit 0 with the lines that are not on the list, 1 when there is none, 2 when it could not run.
other="$(grep -v -E "^:100644 100644 [0-9a-f]+ [0-9a-f]+ M$tab($allowed)\$" <<<"$raw")"
case $? in
0 | 1) ;;
*)
  echo "release-only: scan failed (grep could not run)" >&2
  exit 2
  ;;
esac
[ -z "$other" ] || no "the change is not only release-please's files: $(cut -f2- <<<"$other" | tr '\n' ' ')"
echo true
