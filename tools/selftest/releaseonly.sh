# shellcheck shell=bash
# shellcheck disable=SC2154,SC2034 # sourced by controls.sh: here, t and fail are its variables
# Canaries for decision RO-a (09#5): tools/releaseonly/releaseonly.sh answers "true" only for the
# release App's pull request, from a branch of this repository, that changes nothing but
# release-please's two files. Sourced by
# controls.sh, whose expect, $t, $here and $fail it uses. Every other case must answer "false" (the
# full check runs), and a base that is no commit is exit 2, never "true".
ro="$t/ro"
mkdir -p "$ro/docs"
git -C "$ro" init -q -b main
rogit() { git -C "$ro" -c user.name=canary -c user.email=canary@example.test -c commit.gpgsign=false "$@"; }
printf '# Changelog\n' >"$ro/CHANGELOG.md"
printf '{".": "0.1.0"}\n' >"$ro/.release-please-manifest.json"
printf 'package main\n' >"$ro/main.go"
printf '# Old\n' >"$ro/docs/OLD.md"
rogit add -A
rogit commit -q -m base
robase="$(git -C "$ro" rev-parse HEAD)"
# rochange <function>: one change, made by the function in the scratch repository, on top of the base.
rochange() {
  rogit reset -q --hard "$robase"
  (cd "$ro" && "$@")
  rogit add -A
  rogit commit -q --allow-empty -m change
}
roask() { # <event> <author> <branch>: ask as the runner would
  (cd "$ro" && GITHUB_EVENT_NAME="$1" ERGON_PR_AUTHOR="$2" GITHUB_HEAD_REF="$3" GITHUB_REPOSITORY=canary/ergon ERGON_PR_HEAD_REPO="$rohead" bash "$here/tools/releaseonly/releaseonly.sh" "${4:-$robase}")
}
robot='ergon-release-bot[bot]'
rohead=canary/ergon
robranch='release-please--branches--main--components--ergon'
rorelease() {
  printf '## 0.2.0\n' >>CHANGELOG.md
  printf '{".": "0.2.0"}\n' >.release-please-manifest.json
}
rocode() { rorelease && printf 'package main // changed\n' >main.go; }
roelsewhere() { rorelease && printf 'x\n' >docs/CHANGELOG.md; }
rorename() { git mv docs/OLD.md docs/NEW.md; }
rodelete() { rm CHANGELOG.md; }
rosymlink() { rm CHANGELOG.md && ln -s main.go CHANGELOG.md; }
romode() { chmod +x CHANGELOG.md; }

rochange rorelease
expect RO-release-only good 0 '^true$' -- roask pull_request "$robot" "$robranch"
expect RO-push bad 0 '^false$' -- roask push "$robot" "$robranch"
expect RO-author bad 0 '^false$' -- roask pull_request someone "$robranch"
expect RO-author-empty bad 0 '^false$' -- roask pull_request '' "$robranch"
expect RO-branch bad 0 '^false$' -- roask pull_request "$robot" feat/other
rohead=fork/ergon
expect RO-fork bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rohead=
expect RO-head-empty bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rohead=canary/ergon
expect RO-nobase unreadable 2 'scan failed' -- roask pull_request "$robot" "$robranch" 0000000000000000000000000000000000000000
rochange rocode
expect RO-other-file bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rochange roelsewhere
expect RO-same-name-elsewhere bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rochange rorename
expect RO-rename bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rochange rodelete
expect RO-delete bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rochange rosymlink
expect RO-symlink bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rochange romode
expect RO-mode bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
rochange true
expect RO-empty bad 0 '^false$' -- roask pull_request "$robot" "$robranch"
