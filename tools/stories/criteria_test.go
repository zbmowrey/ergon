package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The criteria below are met by the host (a ruleset, a required check, a scheduled job), not by
// code in this module. Each test holds the committed configuration to what the criterion needs,
// and runs the tool the check runs where there is one. The refusals themselves are the canary
// pull requests of docs/09-repo-guard-rails.md section 10, and the scheduled settings-drift job
// keeps the live rulesets equal to the committed JSON (decision PW-3a).

const (
	justfilePath  = "justfile"
	ciPath        = ".github/workflows/ci.yml"
	releasePath   = ".github/workflows/release.yml"
	scheduledPath = ".github/workflows/scheduled.yml"
	rulesetPath   = ".github/rulesets/main.json"
	settingsPath  = ".github/settings.json"
	floorPath     = ".github/scorecard-floor.json"
)

// repoRoot moves the test to the repository root, where the configuration lives.
func repoRoot(t *testing.T) {
	t.Helper()
	t.Chdir(filepath.Join("..", ".."))
}

func readRepoFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) // #nosec G304 -- a fixed path of this repository
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readRepoJSON(t *testing.T, path string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(readRepoFile(t, path)), into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

type rulesetRule struct {
	Type       string `json:"type"`
	Parameters struct {
		AllowedMergeMethods  []string `json:"allowed_merge_methods"`
		Strict               bool     `json:"strict_required_status_checks_policy"`
		RequiredStatusChecks []struct {
			Context string `json:"context"`
		} `json:"required_status_checks"`
	} `json:"parameters"`
}

type ruleset struct {
	Target      string `json:"target"`
	Enforcement string `json:"enforcement"`
	Conditions  struct {
		RefName struct {
			Include []string `json:"include"`
			Exclude []string `json:"exclude"`
		} `json:"ref_name"`
	} `json:"conditions"`
	BypassActors []json.RawMessage `json:"bypass_actors"`
	Rules        []rulesetRule     `json:"rules"`
}

// mainRuleset reads the ruleset of the default branch and fails unless it is in force for
// everyone: active, on the default branch, with no bypass actor.
func mainRuleset(t *testing.T) ruleset {
	t.Helper()
	var rs ruleset
	readRepoJSON(t, rulesetPath, &rs)
	if rs.Target != "branch" || rs.Enforcement != "active" {
		t.Errorf("%s: target %q enforcement %q, want branch and active", rulesetPath, rs.Target, rs.Enforcement)
	}
	if !slices.Equal(rs.Conditions.RefName.Include, []string{"~DEFAULT_BRANCH"}) || len(rs.Conditions.RefName.Exclude) != 0 {
		t.Errorf("%s: does not cover exactly the default branch: %+v", rulesetPath, rs.Conditions.RefName)
	}
	if len(rs.BypassActors) != 0 {
		t.Errorf("%s: %d bypass actor(s), want none", rulesetPath, len(rs.BypassActors))
	}
	return rs
}

func (rs ruleset) rule(kind string) (rulesetRule, bool) {
	for _, r := range rs.Rules {
		if r.Type == kind {
			return r, true
		}
	}
	return rulesetRule{}, false
}

// requireCheck fails unless the default branch's ruleset requires the named status check.
func requireCheck(t *testing.T, name string) {
	t.Helper()
	r, ok := mainRuleset(t).rule("required_status_checks")
	if !ok {
		t.Fatalf("%s has no required_status_checks rule", rulesetPath)
	}
	for _, c := range r.Parameters.RequiredStatusChecks {
		if c.Context == name {
			return
		}
	}
	t.Errorf("%s does not require the check %q", rulesetPath, name)
}

// recipe returns a justfile recipe's dependencies and its body.
func recipe(t *testing.T, name string) (deps []string, body string) {
	t.Helper()
	lines := strings.Split(readRepoFile(t, justfilePath), "\n")
	head := regexp.MustCompile("^" + regexp.QuoteMeta(name) + `( [^:]*)?:( .*)?$`)
	for i, l := range lines {
		m := head.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		var b []string
		for _, bl := range lines[i+1:] {
			if bl != "" && !strings.HasPrefix(bl, " ") {
				break
			}
			b = append(b, bl)
		}
		return strings.Fields(m[2]), strings.Join(b, "\n")
	}
	t.Fatalf("%s has no recipe %q", justfilePath, name)
	return nil, ""
}

var nextJobRe = regexp.MustCompile(`\n  [a-z][a-z0-9-]*:\n`)

// job returns the text of one job of a workflow file.
func job(t *testing.T, path, name string) string {
	t.Helper()
	_, rest, ok := strings.Cut(readRepoFile(t, path), "\n  "+name+":\n")
	if !ok {
		t.Fatalf("%s has no job %q", path, name)
	}
	if next := nextJobRe.FindStringIndex(rest); next != nil {
		rest = rest[:next[0]]
	}
	return rest
}

func wantAll(t *testing.T, where, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q", where, w)
		}
	}
}

// runTool runs a command at the repository root and returns its exit status and output.
func runTool(t *testing.T, stdin, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...) // #nosec G204 -- fixed tools of this repository
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String()
	}
	t.Fatalf("%s %s could not run: %v", name, strings.Join(args, " "), err)
	return 0, ""
}

// commitlint lints one squash commit message as the commit-format job does: the pull request's
// title with its number, a blank line, its description.
func commitlint(t *testing.T, title string) (int, string) {
	t.Helper()
	return runTool(t, title+" (#7)\n\nA description.\n", "pnpm", "exec", "commitlint")
}

// S-21 criterion 3: the planted hostname of canary D19-private fails a pull request because the
// private-string scan is part of the security job and the ruleset requires that job.
func TestS21_AC3_APlantedPrivateStringFailsARequiredCheck(t *testing.T) {
	repoRoot(t)
	requireCheck(t, "security")
	wantAll(t, ciPath+" job security", job(t, ciPath, "security"),
		"secrets.ERGON_PRIVATE_LIST",
		`ERGON_PRIVATE_LIST="$RUNNER_TEMP/private-list" just scan-private`)
	_, body := recipe(t, "scan-private")
	wantAll(t, "recipe scan-private", body,
		`.tools/privatescan -list "{{private_list}}" "${files[@]}"`,
		`1) echo "private-strings: findings"; rc=1 ;;`,
		`*) echo "private-strings: scan failed (no readable private list, or a file could not be read)"; exit 2 ;;`,
		// PS-c: on a pull request the same step scans the title, description and commit messages.
		`just scan-private-messages "${GITHUB_EVENT_PATH:-}"; m=$?`,
		`exit "$rc"`)
}

// S-24 criterion 1: a squash title that is not a Conventional Commit fails commitlint, the
// commit-format job lints the title (again when it is edited), and the ruleset requires the job.
func TestS24_AC1_ATitleThatIsNotAConventionalCommitFailsTheRequiredCheck(t *testing.T) {
	repoRoot(t)
	for title, rule := range map[string]string{
		"Update stuff":               "type-empty",
		"feature: add the board":     "type-enum",
		"feat(board): add the board": "scope-enum",
		"feat(web): add a board that shows every task of every lane at the same time": "header-max-length",
	} {
		code, out := commitlint(t, title)
		if code == 0 || !strings.Contains(out, rule) {
			t.Errorf("title %q: exit %d, want a refusal naming %s:\n%s", title, code, rule, out)
		}
	}
	if code, out := commitlint(t, "fix(deploy): wait for the image digest"); code != 0 {
		t.Errorf("a Conventional Commit title was refused (exit %d):\n%s", code, out)
	}
	requireCheck(t, "commit-format")
	wantAll(t, ciPath, readRepoFile(t, ciPath), "types: [opened, synchronize, reopened, edited, labeled, unlabeled]")
	wantAll(t, ciPath+" job commit-format", job(t, ciPath, "commit-format"),
		`printf '%s (#%s)\n\n%s\n' "$PR_TITLE" "$PR_NUMBER" "$PR_BODY" | pnpm exec commitlint`)
}

// S-24 criterion 2: the committed ruleset and merge settings leave one way onto main, a squash
// merge of a pull request; the scheduled job compares them with the live ones.
func TestS24_AC2_TheRulesetRefusesAnythingButALinearSquash(t *testing.T) {
	repoRoot(t)
	rs := mainRuleset(t)
	for _, kind := range []string{"required_linear_history", "non_fast_forward", "deletion"} {
		if _, ok := rs.rule(kind); !ok {
			t.Errorf("%s lacks the rule %s", rulesetPath, kind)
		}
	}
	pr, ok := rs.rule("pull_request")
	if !ok || !slices.Equal(pr.Parameters.AllowedMergeMethods, []string{"squash"}) {
		t.Errorf("%s: pull requests may merge by %v, want squash only", rulesetPath, pr.Parameters.AllowedMergeMethods)
	}
	// P3-f: not strict, so parallel pull requests do not go stale on each other's merges.
	if checks, _ := rs.rule("required_status_checks"); checks.Parameters.Strict {
		t.Errorf("%s: strict_required_status_checks_policy is on, want off (decision P3-f)", rulesetPath)
	}
	var settings struct {
		Repo map[string]any `json:"repo"`
	}
	readRepoJSON(t, settingsPath, &settings)
	for key, want := range map[string]bool{"allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": false} {
		if got, ok := settings.Repo[key].(bool); !ok || got != want {
			t.Errorf("%s: repo.%s is %v, want %v", settingsPath, key, settings.Repo[key], want)
		}
	}
	wantAll(t, scheduledPath+" job settings-drift", job(t, scheduledPath, "settings-drift"), "run: just settings-check")
	_, body := recipe(t, "settings-check")
	wantAll(t, "recipe settings-check", body, ".github/rulesets/*.json", `echo "DRIFT  $1"`)
}

// S-24 criterion 3: release-please runs on every push to main, proposes the version and the
// changelog from the commits, and its pull request's title passes the commit check; the tag it
// makes starts the artifacts job. The last release left the manifest and the changelog agreeing.
func TestS24_AC3_AReleasePullRequestIsProposedFromTheCommits(t *testing.T) {
	repoRoot(t)
	var cfg struct {
		ReleaseType  string `json:"release-type"`
		TitlePattern string `json:"pull-request-title-pattern"`
		Packages     map[string]struct {
			ChangelogPath string `json:"changelog-path"`
		} `json:"packages"`
	}
	readRepoJSON(t, "release-please-config.json", &cfg)
	if cfg.ReleaseType != "go" || cfg.Packages["."].ChangelogPath != "CHANGELOG.md" {
		t.Errorf("release-please-config.json: release type %q, changelog %q", cfg.ReleaseType, cfg.Packages["."].ChangelogPath)
	}
	var manifest map[string]string
	readRepoJSON(t, ".release-please-manifest.json", &manifest)
	version := manifest["."]
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(version) {
		t.Fatalf(".release-please-manifest.json: version %q is not a semver", version)
	}
	latest := regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\]`).FindStringSubmatch(readRepoFile(t, "CHANGELOG.md"))
	if latest == nil || latest[1] != version {
		t.Errorf("CHANGELOG.md's newest entry is %v, the manifest says %s", latest, version)
	}
	title := strings.NewReplacer("${component}", "", "${version}", version).Replace(cfg.TitlePattern)
	if title == cfg.TitlePattern {
		t.Fatalf("the title pattern %q has no version", cfg.TitlePattern)
	}
	if code, out := commitlint(t, title); code != 0 {
		t.Errorf("the release pull request's title %q fails commitlint (exit %d):\n%s", title, code, out)
	}
	wantAll(t, releasePath, readRepoFile(t, releasePath), "    branches: [main]\n    tags: [\"v*\"]")
	wantAll(t, releasePath+" job release-please", job(t, releasePath, "release-please"),
		"if: github.ref == 'refs/heads/main'",
		"uses: googleapis/release-please-action@",
		"config-file: release-please-config.json",
		"manifest-file: .release-please-manifest.json")
	wantAll(t, releasePath+" job artifacts", job(t, releasePath, "artifacts"), "if: startsWith(github.ref, 'refs/tags/v')")
}

// scorecardResult writes a Scorecard result in which every check scores its floor, except the
// named one, which scores one less.
func scorecardResult(t *testing.T, floors map[string]int, lower string) string {
	t.Helper()
	type check struct {
		Name  string `json:"name"`
		Score int    `json:"score"`
	}
	checks := make([]check, 0, len(floors))
	for name, floor := range floors {
		if name == lower {
			floor--
		}
		checks = append(checks, check{name, floor})
	}
	b, err := json.Marshal(map[string]any{"checks": checks})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "scorecard.json")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// S-24 criterion 4: the floor check passes a result at the floor, fails one under it naming the
// check, never reads an empty result as a pass, and runs on the schedule against main.
func TestS24_AC4_AScorecardResultUnderItsFloorFailsTheScheduledCheck(t *testing.T) {
	repoRoot(t)
	var file struct {
		Floor map[string]int `json:"floor"`
	}
	readRepoJSON(t, floorPath, &file)
	if code, out := runTool(t, "", "just", "scorecard-floor", scorecardResult(t, file.Floor, "")); code != 0 {
		t.Errorf("a result at the floor: exit %d, want 0:\n%s", code, out)
	}
	held := 0
	for name, floor := range file.Floor {
		if floor == 0 {
			continue // nothing is under a floor of 0
		}
		held++
		code, out := runTool(t, "", "just", "scorecard-floor", scorecardResult(t, file.Floor, name))
		want := name + ": " + strconv.Itoa(floor-1) + " is under the floor " + strconv.Itoa(floor)
		if code != 1 || !strings.Contains(out, want) {
			t.Errorf("%s one under its floor: exit %d, want 1 and %q:\n%s", name, code, want, out)
		}
	}
	if held == 0 {
		t.Errorf("%s holds no floor above 0", floorPath)
	}
	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(empty, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runTool(t, "", "just", "scorecard-floor", empty); code != 2 {
		t.Errorf("an empty result: exit %d, want 2 (scan failed):\n%s", code, out)
	}
	wantAll(t, scheduledPath, readRepoFile(t, scheduledPath), "  schedule:\n    - cron:")
	wantAll(t, scheduledPath+" job scorecard-floor", job(t, scheduledPath, "scorecard-floor"),
		"run: just scorecard-scan scorecard.json",
		"run: just scorecard-floor scorecard.json")
}

// S-29 criterion 3: the planted import of canary D1-core-imports-framework fails a pull request
// because check runs arch, arch runs the role map's checks, and the ruleset requires check.
func TestS29_AC3_APlantedForbiddenImportFailsARequiredCheck(t *testing.T) {
	repoRoot(t)
	requireCheck(t, "check")
	wantAll(t, ciPath+" job check", job(t, ciPath, "check"), "run: just check")
	if deps, _ := recipe(t, "check"); !slices.Contains(deps, "arch") {
		t.Errorf("recipe check does not run arch: %v", deps)
	}
	_, body := recipe(t, "arch")
	wantAll(t, "recipe arch", body,
		`for check in rolemap-check depguard arch-lint arch-closure; do just "$check" || fail=1; done`,
		"exit $fail")
	for name, want := range map[string]string{
		"depguard":     "golangci-lint run --enable-only depguard ./...",
		"arch-lint":    "go-arch-lint check",
		"arch-closure": "D1 closure: these packages under internal/ reach go.laravel.com:",
	} {
		_, b := recipe(t, name)
		wantAll(t, "recipe "+name, b, want)
	}
}
