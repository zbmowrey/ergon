#!/usr/bin/env bash
# W7-08 (OSPS LE-01.01, decision CO-b): a Developer Certificate of Origin sign-off on every commit.
# ci.yml's commit-format job (a required check) runs it on every pull request and on the commit that
# lands on main; the commit-msg hook runs `message` locally. CONTRIBUTING.md says how to sign off.
#
#   dco.sh commits <base> <head>   every non-merge commit in base..head carries
#                                  "Signed-off-by: <name> <its author's email>"
#   dco.sh message <file>          the message (a commit, or a pull request's title and description,
#                                  which become the squash commit) carries a well-formed
#                                  "Signed-off-by: <name> <email>" line
#   dco.sh landed                  `message` on HEAD's commit (the push to main)
#   dco.sh signoff <file>          add the committer's sign-off to a message being written
#                                  (the prepare-commit-msg hook), unless it is there already
#
# The two bots that cannot sign off are exempt, and only where their identity cannot be set by the
# pull request's content: on a pull request ERGON_PR_AUTHOR (ci.yml sets it from the event) must be
# the bot AND, for `commits`, each exempt commit must carry that bot's author address; on main the
# landed commit's author address must be the bot's (a squash merge keeps the pull request's author).
# Exit 0: signed. 1: a commit or message without a sign-off, each named. 2: could not judge.
# Written for bash 3.2 (macOS) too.
set -uo pipefail

trailer='^Signed-off-by: [^<>]*[^<> ] <[^<>@ ]+@[^<>@ ]+>[[:space:]]*$'

# bot_email <login>: the author address of an exempt bot, or nothing.
bot_email() {
  case "$1" in
  'dependabot[bot]') echo '49699333+dependabot[bot]@users.noreply.github.com' ;;
  'ergon-release-bot[bot]') echo '368064423+ergon-release-bot[bot]@users.noreply.github.com' ;;
  *) echo '' ;;
  esac
}

is_bot_email() {
  [ "$1" = "$(bot_email 'dependabot[bot]')" ] || [ "$1" = "$(bot_email 'ergon-release-bot[bot]')" ]
}

commits() {
  local base="$1" head="$2" bad=0 n=0 sha email exempt list
  for ref in "$base" "$head"; do
    git rev-parse --verify --quiet "$ref^{commit}" >/dev/null || {
      echo "dco: scan failed ($ref is not a commit here; fetch more history)"
      exit 2
    }
  done
  exempt="$(bot_email "${ERGON_PR_AUTHOR:-}")"
  # A failed listing is "could not judge", never an empty, clean range.
  list="$(git rev-list --no-merges "$base..$head")" || {
    echo "dco: scan failed (git rev-list $base..$head)"
    exit 2
  }
  while read -r sha; do
    [ -n "$sha" ] || continue
    n=$((n + 1))
    email="$(git log -1 --format=%ae "$sha")"
    if [ -n "$exempt" ] && [ "$email" = "$exempt" ]; then
      echo "dco: $sha is ${ERGON_PR_AUTHOR}'s own commit (exempt)"
      continue
    fi
    if ! git log -1 --format=%B "$sha" | grep -E "$trailer" | grep -i -F "<$email>" >/dev/null; then
      echo "dco: $sha has no Signed-off-by for its author <$email>: $(git log -1 --format=%s "$sha")"
      bad=1
    fi
  done <<<"$list"
  if [ "$bad" -ne 0 ]; then
    echo "dco: unsigned commits (sign off with git commit -s; amend with git rebase --signoff $base)"
    exit 1
  fi
  echo "dco: $n commit(s) signed off"
}

message() {
  local f="$1"
  [ -r "$f" ] || {
    echo "dco: scan failed (cannot read $f)"; exit 2
  }
  if [ -n "$(bot_email "${ERGON_PR_AUTHOR:-}")" ]; then
    echo "dco: ${ERGON_PR_AUTHOR}'s pull request (exempt)"
    return
  fi
  # git's own comment lines (an editor-written message) are not part of the commit.
  if grep -v '^#' "$f" | grep -E "$trailer" >/dev/null; then
    echo "dco: the message is signed off"
  else
    echo "dco: the message has no Signed-off-by: <name> <email> line (git commit -s; on a pull request, end the description with it)"
    exit 1
  fi
}

landed() {
  local email
  email="$(git log -1 --format=%ae HEAD)" || {
    echo "dco: scan failed (no HEAD commit)"; exit 2
  }
  if is_bot_email "$email"; then
    echo "dco: HEAD is a bot's commit <$email> (exempt)"
    return
  fi
  ERGON_PR_AUTHOR='' message <(git log -1 --format=%B HEAD)
}

signoff() {
  local name email
  name="$(git config user.name)"
  email="$(git config user.email)"
  if [ -z "$name" ] || [ -z "$email" ]; then
    echo "dco: set git config user.name and user.email to sign off"
    exit 2
  fi
  git interpret-trailers --in-place --if-exists addIfDifferent --trailer "Signed-off-by: $name <$email>" "$1"
}

case "${1:-}" in
commits)
  [ $# -eq 3 ] || {
    echo "usage: dco.sh commits <base> <head>"; exit 2
  }
  commits "$2" "$3"
  ;;
message)
  [ $# -eq 2 ] || {
    echo "usage: dco.sh message <file>"; exit 2
  }
  message "$2"
  ;;
landed) landed ;;
signoff)
  [ $# -eq 2 ] || {
    echo "usage: dco.sh signoff <file>"; exit 2
  }
  signoff "$2"
  ;;
*)
  echo "usage: dco.sh commits <base> <head> | message <file> | landed | signoff <file>"; exit 2
  ;;
esac
