# shellcheck shell=bash
# shellcheck disable=SC2154 # sourced by controls.sh: here, t and fail are its variables
# Canaries for W7-08 (OSPS LE-01.01): tools/dco/dco.sh refuses a commit or a pull request
# description without a DCO sign-off, and exempts the two bots only by an identity the pull
# request's content cannot set. Sourced by controls.sh, whose expect, $t and $here it uses.
dc="$t/dco"
mkdir -p "$dc"
git -C "$dc" init -q -b main
dcgit() { git -C "$dc" -c user.name=canary -c user.email=1+canary@users.noreply.github.com -c commit.gpgsign=false "$@"; }
dcbot() { git -C "$dc" -c user.name='dependabot[bot]' -c user.email='49699333+dependabot[bot]@users.noreply.github.com' -c commit.gpgsign=false "$@"; }
dcgit commit -q --allow-empty -m base
dcbase="$(git -C "$dc" rev-parse HEAD)"
dcrun() { (cd "$dc" && ERGON_PR_AUTHOR="${dcauthor:-}" bash "$here/tools/dco/dco.sh" "$@"); }
dcreset() { dcgit reset -q --hard "$dcbase"; }
dcauthor=someone

dcgit commit -q --allow-empty -s -m "docs: signed"
expect DCO-signed good 0 '' -- dcrun commits "$dcbase" HEAD
dcgit commit -q --allow-empty -m "docs: unsigned"
expect DCO-unsigned bad 1 'has no Signed-off-by for its author' -- dcrun commits "$dcbase" HEAD
dcreset
dcgit commit -q --allow-empty -m "docs: signed by another" -m "Signed-off-by: Other <2+other@users.noreply.github.com>"
expect DCO-other-signer bad 1 'has no Signed-off-by for its author' -- dcrun commits "$dcbase" HEAD
dcreset
dcgit commit -q --allow-empty -m "docs: quoted" -m "  Signed-off-by: canary <1+canary@users.noreply.github.com>"
expect DCO-not-a-trailer bad 1 'has no Signed-off-by for its author' -- dcrun commits "$dcbase" HEAD
dcreset
dcbot commit -q --allow-empty -m "build(deps): bump x"
expect DCO-bot-spoofed bad 1 'has no Signed-off-by for its author' -- dcrun commits "$dcbase" HEAD
dcauthor='dependabot[bot]'
expect DCO-bot-own-commit good 0 '' -- dcrun commits "$dcbase" HEAD
dcgit commit -q --allow-empty -m "fix: a person's unsigned commit on the bot's branch"
expect DCO-bot-branch-person bad 1 'has no Signed-off-by for its author' -- dcrun commits "$dcbase" HEAD
dcauthor=someone
expect DCO-nobase unreadable 2 'scan failed' -- dcrun commits 0000000000000000000000000000000000000000 HEAD
dcreset

printf 'docs: x (#1)\n\nBody.\r\n\r\nSigned-off-by: canary <1+canary@users.noreply.github.com>\r\n' >"$t/dco-pr-good"
printf 'docs: x (#1)\n\nBody.\n' >"$t/dco-pr-bad"
printf 'docs: x (#1)\n\nSigned-off-by: canary\n' >"$t/dco-pr-malformed"
printf 'docs: x\n\n# Signed-off-by: canary <1+canary@users.noreply.github.com>\n' >"$t/dco-pr-comment"
expect DCO-description good 0 '' -- dcrun message "$t/dco-pr-good"
expect DCO-description-missing bad 1 'no Signed-off-by' -- dcrun message "$t/dco-pr-bad"
expect DCO-description-malformed bad 1 'no Signed-off-by' -- dcrun message "$t/dco-pr-malformed"
expect DCO-description-comment bad 1 'no Signed-off-by' -- dcrun message "$t/dco-pr-comment"
dcauthor='dependabot[bot]'
expect DCO-description-bot good 0 '' -- dcrun message "$t/dco-pr-bad"
dcauthor=someone

dcgit commit -q --allow-empty -m "docs: landed unsigned"
expect DCO-landed-unsigned bad 1 'no Signed-off-by' -- dcrun landed
dcgit commit -q --allow-empty -s -m "docs: landed signed"
expect DCO-landed-signed good 0 '' -- dcrun landed
dcbot commit -q --allow-empty -m "build(deps): bump y"
expect DCO-landed-bot good 0 '' -- dcrun landed

# The prepare-commit-msg hook's sign-off: added once, before git's comment lines, and then passes.
printf 'docs: hooked\n\n# Please enter the commit message.\n' >"$t/dco-hook"
dcsign() {
  (
    cd "$dc" || exit 2
    git config user.name canary
    git config user.email 1+canary@users.noreply.github.com
    bash "$here/tools/dco/dco.sh" signoff "$t/dco-hook" || exit 2
    bash "$here/tools/dco/dco.sh" signoff "$t/dco-hook" || exit 2
    [ "$(grep -c '^Signed-off-by: canary <1+canary@users.noreply.github.com>$' "$t/dco-hook")" = 1 ] || exit 1
    grep -v '^#' "$t/dco-hook" | grep '^Signed-off-by' >/dev/null || exit 1
    bash "$here/tools/dco/dco.sh" message "$t/dco-hook"
  )
}
expect DCO-hook-signs good 0 '' -- dcsign
