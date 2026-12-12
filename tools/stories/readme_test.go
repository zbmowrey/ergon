package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// S-01 is judged in two ways. Criteria 1 and 2 are a reading (the first-screen passage and the
// design section are prose), and the exit review of docs/review-w1-19 did that reading. These
// tests hold the words and places that reading relied on, so the README cannot drift away from
// them unseen; none of them claims to judge the prose. Each check takes the README's text, so
// each test also runs it on a README made worse and wants the refusal.

const readmePath = "README.md"

// firstScreen returns the README up to its second heading: what is read before scrolling.
func firstScreen(readme string) string {
	_, rest, _ := strings.Cut(readme, "\n## ")
	if rest == "" {
		return readme
	}
	return readme[:len(readme)-len(rest)-4]
}

// section returns the text of a level-2 section, from its heading to the next heading.
func section(readme, heading string) string {
	_, rest, ok := strings.Cut(readme, "\n## "+heading+"\n")
	if !ok {
		return ""
	}
	if next := strings.Index(rest, "\n## "); next >= 0 {
		rest = rest[:next]
	}
	return rest
}

func lacking(where, text string, wants ...string) []string {
	var out []string
	for _, w := range wants {
		if !strings.Contains(text, w) {
			out = append(out, where+" lacks "+w)
		}
	}
	return out
}

// s01Criterion1 holds the first-screen passage: the name, its origin and what it does with work.
func s01Criterion1(readme string) []string {
	screen := strings.Join(strings.Fields(firstScreen(readme)), " ")
	out := lacking("the first screen", screen, "# Ergon", "Greek", "the work", "Aristotle", "proper", "function")
	return append(out, lacking("the first screen", screen,
		"holds it, hands it out, shows it moving, and records it done")...)
}

// s01Criterion2 holds the design section: the meaning shapes the design and is linked into the docs.
func s01Criterion2(readme string) []string {
	design := strings.Join(strings.Fields(section(readme, "How the name shapes the design")), " ")
	if design == "" {
		return []string{"the README has no section \"How the name shapes the design\""}
	}
	out := lacking("the design section", design,
		"Every task states its function", "Every agent has a function",
		"Done means the work is verified", "Everything that happens to a task is recorded",
		"(docs/02-domain-model.md)" /* tasks and agents */, "(docs/03-definition-of-done.md)")
	if !strings.Contains(design, "verified") || !strings.Contains(design, "not when someone says so") {
		out = append(out, "the design section does not say a task is done when its work is verified")
	}
	return out
}

var (
	badgeRe = regexp.MustCompile(`^\[!\[([^\]]+)\]\(([^)]+)\)\]\(([^)]+)\)$`)
	linkRe  = regexp.MustCompile(`\]\(([^)#]+)(?:#[^)]*)?\)`)
)

// s01Criterion3 holds the parts of the README the criterion lists, as badges, headings and links.
func s01Criterion3(readme string) []string {
	var out []string
	badges := map[string]string{
		"CI":                "actions/workflows/ci.yml/badge.svg",
		"Release":           "img.shields.io/github/v/release/zbmowrey/ergon",
		"OpenSSF Scorecard": "api.scorecard.dev/projects/github.com/zbmowrey/ergon/badge",
		"License: MIT":      "img.shields.io/github/license/zbmowrey/ergon",
	}
	under := strings.Join(strings.Split(readme, "\n")[:8], "\n")
	for alt, url := range badges {
		found := false
		for l := range strings.SplitSeq(under, "\n") {
			if m := badgeRe.FindStringSubmatch(l); m != nil && m[1] == alt && strings.Contains(m[2], url) {
				found = true
			}
		}
		if !found {
			out = append(out, "no badge "+alt+" ("+url+") directly under the title")
		}
	}
	for _, h := range []string{"Who it is for", "Quick start", "Interfaces", "Contributing, security and licence"} {
		if section(readme, h) == "" {
			out = append(out, "the README has no section "+h)
		}
	}
	users := section(readme, "Who it is for")
	out = append(out, lacking("the users section", users, "**The Producer**", "**The Consumer**", "**The Observer**")...)
	out = append(out, lacking("the interfaces section", section(readme, "Interfaces"),
		"(docs/04-api.md)", "(docs/openapi.yaml)", "(docs/05-mcp.md)")...)
	out = append(out, lacking("the last section", section(readme, "Contributing, security and licence"),
		"(CONTRIBUTING.md)", "(SECURITY.md)", "(LICENSE)")...)
	return out
}

// readmeLinkTargets returns the repository files the README links to.
func readmeLinkTargets(readme string) []string {
	var out []string
	for _, m := range linkRe.FindAllStringSubmatch(readme, -1) {
		if !strings.Contains(m[1], "://") {
			out = append(out, m[1])
		}
	}
	return out
}

func readReadme(t *testing.T) string {
	t.Helper()
	repoRoot(t)
	return readRepoFile(t, readmePath)
}

func wantNone(t *testing.T, found []string) {
	t.Helper()
	for _, f := range found {
		t.Error(f)
	}
}

func wantRefusal(t *testing.T, name string, found []string) {
	t.Helper()
	if len(found) == 0 {
		t.Errorf("%s: a README made worse was not refused", name)
	}
}

// S-01 criterion 1: the first screen gives the name, its origin and what the service does with work.
func TestS01_AC1_TheFirstScreenGivesTheNameItsOriginAndWhatTheServiceDoesWithWork(t *testing.T) {
	readme := readReadme(t)
	wantNone(t, s01Criterion1(readme))
	wantRefusal(t, "no origin", s01Criterion1(strings.ReplaceAll(readme, "Aristotle", "a philosopher")))
	wantRefusal(t, "the work verbs moved out of the first screen",
		s01Criterion1(strings.Replace(readme, "holds it, hands it out, shows it moving, and records it done", "does something", 1)+"\n## Later\n\nholds it, hands it out, shows it moving, and records it done.\n"))
}

// S-01 criterion 2: the meaning does work in the design section, which links into the docs.
func TestS01_AC2_TheMeaningShapesTheDesignAndIsNotOnlyAQuotation(t *testing.T) {
	readme := readReadme(t)
	wantNone(t, s01Criterion2(readme))
	wantRefusal(t, "no design section", s01Criterion2(strings.Replace(readme, "## How the name shapes the design", "## Design", 1)))
	wantRefusal(t, "no verified-done bullet", s01Criterion2(strings.Replace(readme, "Done means the work is verified", "Done means done", 1)))
}

// S-01 criterion 3: badges, the three users, quick start, API and MCP pointers, licence and
// security policy; every file the README links to exists.
func TestS01_AC3_TheReadmeHasTheBadgesUsersQuickStartPointersLicenceAndSecurityPolicy(t *testing.T) {
	readme := readReadme(t)
	wantNone(t, s01Criterion3(readme))
	for _, target := range readmeLinkTargets(readme) {
		if _, err := os.Stat(filepath.FromSlash(target)); err != nil {
			t.Errorf("the README links to %s, which does not exist", target)
		}
	}
	wantRefusal(t, "no Scorecard badge", s01Criterion3(strings.Replace(readme, "api.scorecard.dev", "example.invalid", 1)))
	wantRefusal(t, "no Observer", s01Criterion3(strings.ReplaceAll(readme, "**The Observer**", "**Someone**")))
	wantRefusal(t, "no security policy link", s01Criterion3(strings.ReplaceAll(readme, "(SECURITY.md)", "(security)")))
}

// S-01 criterion 4: the README holds nothing private (D-19). The private list is a secret the
// maintainer holds, so the test runs the scan tool on the README with a planted entry (the
// canary), and holds the security job, which scans every tracked file and the README among them, to be required.
func TestS01_AC4_TheReadmeHoldsNothingPrivate(t *testing.T) {
	readme := readReadme(t)
	dir := t.TempDir()
	list := filepath.Join(dir, "list")
	if err := os.WriteFile(list, []byte("# planted\nhost-that-is-private.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	planted := filepath.Join(dir, "README.md")
	if err := os.WriteFile(planted, []byte(readme+"\nSee host-that-is-private.example.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runTool(t, "", "go", "run", "./tools/privatescan", "-list", list, planted); code != 1 {
		t.Errorf("a README with a planted private string: exit %d, want 1:\n%s", code, out)
	}
	if code, out := runTool(t, "", "go", "run", "./tools/privatescan", "-list", list, readmePath); code != 0 {
		t.Errorf("the README against the planted list: exit %d, want 0:\n%s", code, out)
	}
	requireCheck(t, "security")
	_, body := recipe(t, "scan-private")
	wantAll(t, "recipe scan-private", body, "git ls-files")
}

// S-01 criterion 5: the phase 1 exit test finds the README and criteria 1 to 4 hold for it.
func TestS01_AC5_TheReadmeExistsAndCriteria1To4HoldForIt(t *testing.T) {
	readme := readReadme(t)
	if len(strings.TrimSpace(readme)) == 0 {
		t.Fatal("README.md is empty")
	}
	if code, out := runTool(t, "", "git", "ls-files", "--error-unmatch", readmePath); code != 0 {
		t.Errorf("README.md is not a tracked file:\n%s", out)
	}
	wantNone(t, s01Criterion1(readme))
	wantNone(t, s01Criterion2(readme))
	wantNone(t, s01Criterion3(readme))
	wantRefusal(t, "an empty README", s01Criterion1(""))
}
