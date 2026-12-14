// Command testframe holds the test-strength checks of docs/03-definition-of-done.md section 6
// that no off-the-shelf tool gives as needed:
//
//	testframe coverage   T2: every measured package at or above its floor, and the lines this
//	                     change adds at or above the diff floor (DOD-S-10)
//	testframe mutation   T3: every package of a gremlins report at or above the efficacy floor
//	testframe isolation  T6: every Go package with tests runs them under goleak's TestMain check
//
// Each finding starts with its rule id. Exit status: 0 clean, 1 findings, 2 the check could not
// run (no profile, no git base, an unreadable file), which is never read as a pass.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, out io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(out, "usage: testframe coverage|mutation|isolation [flags]")
		return 2
	}
	var (
		findings []string
		summary  string
		err      error
	)
	switch args[0] {
	case "coverage":
		findings, summary, err = coverageCmd(args[1:], out)
	case "mutation":
		findings, summary, err = mutationCmd(args[1:], out)
	case "isolation":
		findings, summary, err = isolationCmd(args[1:], out)
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		_, _ = fmt.Fprintf(out, "testframe %s: check failed (%v)\n", args[0], err)
		return 2
	}
	for _, f := range findings {
		_, _ = fmt.Fprintln(out, f)
	}
	_, _ = fmt.Fprintln(out, summary)
	if len(findings) > 0 {
		return 1
	}
	return 0
}

// config is tools/testframe/coverage.json.
type config struct {
	Comment      string  `json:"_comment"`
	Module       string  `json:"module"`
	PackageFloor float64 `json:"packageFloor"`
	// PackageFloors raises the floor of the packages named, to what each reached (G10's ratchet).
	PackageFloors map[string]float64 `json:"packageFloors"`
	DiffFloor     float64            `json:"diffFloor"`
	TestSupport   []string           `json:"testSupport"`
	Exempt        []exempt           `json:"exempt"`
	Isolation     []exempt           `json:"isolationExempt"`
}

// exempt is a package left out of one check, with the reason and when it ends.
type exempt struct {
	Package string `json:"package"`
	Why     string `json:"why"`
}

func readConfig(p string) (config, error) {
	var c config
	b, err := os.ReadFile(p) // #nosec G304 -- the path is a flag of a developer tool
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", p, err)
	}
	if c.Module == "" || c.PackageFloor <= 0 || c.DiffFloor <= 0 {
		return c, fmt.Errorf("%s: module, packageFloor and diffFloor are required", p)
	}
	for p, f := range c.PackageFloors {
		if f < c.PackageFloor || f > 100 {
			return c, fmt.Errorf("%s: the floor of %s (%v) is not between packageFloor and 100", p, p, f)
		}
	}
	for _, e := range append(append([]exempt(nil), c.Exempt...), c.Isolation...) {
		if strings.TrimSpace(e.Why) == "" {
			return c, fmt.Errorf("%s: the exemption of %s gives no reason", p, e.Package)
		}
	}
	return c, nil
}

// under reports whether pkg (a path relative to the module root, "." for the root) is dir or
// below it.
func under(pkg, dir string) bool {
	return pkg == dir || strings.HasPrefix(pkg, dir+"/")
}

func (c config) testSupport(pkg string) bool {
	for _, d := range c.TestSupport {
		if under(pkg, d) {
			return true
		}
	}
	return false
}

func listed(list []exempt, pkg string) bool {
	for _, e := range list {
		if e.Package == pkg {
			return true
		}
	}
	return false
}

// block is one block of a coverage profile.
type block struct {
	file       string // relative to the module root
	start, end int    // lines
	stmts      int
	hit        bool
}

var profileRe = regexp.MustCompile(`^(.+):(\d+)\.(\d+),(\d+)\.(\d+) (\d+) (\d+)$`)

// readProfile reads a coverage profile. With -coverpkg each test binary reports every block,
// so a block seen more than once counts as covered if any run covered it.
func readProfile(p, module string) ([]block, error) {
	f, err := os.Open(p) // #nosec G304 -- the path is a flag of a developer tool
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	index := map[string]int{}
	var blocks []block
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m := profileRe.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		rel, ok := strings.CutPrefix(m[1], module+"/")
		if !ok {
			continue
		}
		start, _ := strconv.Atoi(m[2])
		end, _ := strconv.Atoi(m[4])
		stmts, _ := strconv.Atoi(m[6])
		hit := m[7] != "0"
		key := strings.Join(m[1:7], ":")
		if i, seen := index[key]; seen {
			blocks[i].hit = blocks[i].hit || hit
			continue
		}
		index[key] = len(blocks)
		blocks = append(blocks, block{file: rel, start: start, end: end, stmts: stmts, hit: hit})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("%s holds no block of module %s", p, module)
	}
	return blocks, nil
}

func pkgOf(file string) string {
	return path.Dir(file)
}

var generatedRe = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

// generated reports whether a Go file carries the standard "Code generated ... DO NOT EDIT." line.
func generated(root, file string, cache map[string]bool) (bool, error) {
	if g, ok := cache[file]; ok {
		return g, nil
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file))) // #nosec G304 -- a file named by the profile
	if err != nil {
		return false, err
	}
	g := generatedRe.Match(b)
	cache[file] = g
	return g, nil
}

// measuredBlocks drops the blocks of generated files and test-support packages.
func measuredBlocks(root string, cfg config, blocks []block) ([]block, error) {
	gen := map[string]bool{}
	var measured []block
	for _, b := range blocks {
		g, err := generated(root, b.file, gen)
		if err != nil {
			return nil, err
		}
		if !g && !cfg.testSupport(pkgOf(b.file)) {
			measured = append(measured, b)
		}
	}
	return measured, nil
}

// coverageCmd checks the package floors and the coverage of the changed lines.
func coverageCmd(args []string, out io.Writer) ([]string, string, error) {
	fl := flag.NewFlagSet("coverage", flag.ContinueOnError)
	fl.SetOutput(out)
	profile := fl.String("profile", ".tools/coverage.out", "the merged coverage profile of go test -coverpkg=./...")
	cfgPath := fl.String("config", "tools/testframe/coverage.json", "floors and exemptions")
	root := fl.String("root", ".", "the module root")
	base := fl.String("base", "", "the git revision the change is measured against (default: ERGON_COVERAGE_BASE, else the merge base with origin/main)")
	if err := fl.Parse(args); err != nil {
		return nil, "", err
	}
	cfg, err := readConfig(*cfgPath)
	if err != nil {
		return nil, "", err
	}
	blocks, err := readProfile(*profile, cfg.Module)
	if err != nil {
		return nil, "", err
	}
	measured, err := measuredBlocks(*root, cfg, blocks)
	if err != nil {
		return nil, "", err
	}
	findings, pkgSummary := packageFloors(cfg, measured)
	changed, err := changedLines(*root, *base)
	if err != nil {
		return nil, "", err
	}
	diffFindings, diffSummary := diffCoverage(cfg, measured, changed)
	return append(findings, diffFindings...), pkgSummary + "\n" + diffSummary, nil
}

func pct(covered, total int) float64 {
	if total == 0 {
		return 100
	}
	return 100 * float64(covered) / float64(total)
}

// coverTally counts one package's statements and the covered ones.
type coverTally struct{ covered, total int }

func tallyPackages(blocks []block) map[string]*coverTally {
	pkgs := map[string]*coverTally{}
	for _, b := range blocks {
		p := pkgOf(b.file)
		if pkgs[p] == nil {
			pkgs[p] = &coverTally{}
		}
		pkgs[p].total += b.stmts
		if b.hit {
			pkgs[p].covered += b.stmts
		}
	}
	return pkgs
}

// staleEntries names the exemptions and raised floors whose package has no measured statements.
func staleEntries(cfg config, pkgs map[string]*coverTally) []string {
	var findings []string
	for _, e := range cfg.Exempt {
		if pkgs[e.Package] == nil {
			findings = append(findings, fmt.Sprintf("T2-exempt %s: exempted in the config but has no measured statements; remove the exemption", e.Package))
		}
	}
	floors := make([]string, 0, len(cfg.PackageFloors))
	for p := range cfg.PackageFloors {
		floors = append(floors, p)
	}
	sort.Strings(floors)
	for _, p := range floors {
		if pkgs[p] == nil {
			findings = append(findings, fmt.Sprintf("T2-floor %s: has a floor in the config but no measured statements; remove the floor", p))
		}
	}
	return findings
}

func packageFloors(cfg config, blocks []block) ([]string, string) {
	pkgs := tallyPackages(blocks)
	names := make([]string, 0, len(pkgs))
	for p := range pkgs {
		names = append(names, p)
	}
	sort.Strings(names)
	var findings []string
	checked := 0
	for _, p := range names {
		t := pkgs[p]
		if t.total == 0 || listed(cfg.Exempt, p) {
			continue
		}
		checked++
		floor := max(cfg.PackageFloor, cfg.PackageFloors[p])
		if got := pct(t.covered, t.total); got < floor {
			findings = append(findings, fmt.Sprintf("T2-package %s: %.1f%% of %d statements covered, under the floor of %.0f%%",
				p, got, t.total, floor))
		}
	}
	findings = append(findings, staleEntries(cfg, pkgs)...)
	return findings, fmt.Sprintf("coverage: %d packages measured against the %.0f%% floor (%d with a raised floor), %d exempt with a reason, %d finding(s)",
		checked, cfg.PackageFloor, len(cfg.PackageFloors), len(cfg.Exempt), len(findings))
}

// changedLines returns, per Go file, the lines added or changed since base, from git diff.
func changedLines(root, base string) (map[string][]int, error) {
	if base == "" {
		base = os.Getenv("ERGON_COVERAGE_BASE")
	}
	if base == "" {
		mb, err := gitOut(root, "merge-base", "origin/main", "HEAD")
		if err != nil {
			return nil, fmt.Errorf("no base to measure the change against (set ERGON_COVERAGE_BASE or fetch origin/main): %w", err)
		}
		base = strings.TrimSpace(mb)
	}
	diff, err := gitOut(root, "diff", "-U0", "--no-color", "--no-ext-diff", base, "--", "*.go")
	if err != nil {
		return nil, fmt.Errorf("git diff against %s: %w", base, err)
	}
	changed := parseDiff(diff)
	// A new file not yet added to git is all change.
	untracked, err := gitOut(root, "ls-files", "--others", "--exclude-standard", "--", "*.go")
	if err != nil {
		return nil, err
	}
	for f := range strings.FieldsSeq(untracked) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f))) // #nosec G304 -- a file git lists
		if err != nil {
			return nil, err
		}
		for i := 1; i <= bytes.Count(b, []byte("\n")); i++ {
			changed[f] = append(changed[f], i)
		}
	}
	return changed, nil
}

// gitOut runs git in root and returns its standard output.
func gitOut(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // dev tool: callers pass fixed git subcommands
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return string(b), nil
}

var hunkRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// parseDiff maps each file of a zero-context diff to the line numbers it adds or changes.
func parseDiff(diff string) map[string][]int {
	changed := map[string][]int{}
	file := ""
	for l := range strings.SplitSeq(diff, "\n") {
		if f, ok := strings.CutPrefix(l, "+++ "); ok {
			file, _ = strings.CutPrefix(f, "b/")
			if f == "/dev/null" {
				file = ""
			}
			continue
		}
		m := hunkRe.FindStringSubmatch(l)
		if m == nil || file == "" {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		for i := start; i < start+n; i++ {
			changed[file] = append(changed[file], i)
		}
	}
	return changed
}

// lineCoverage reports whether a line holds a statement of the blocks and whether it ran.
func lineCoverage(blocks []block, line int) (measurable, hit bool) {
	for _, b := range blocks {
		if line >= b.start && line <= b.end {
			measurable = true
			hit = hit || b.hit
		}
	}
	return measurable, hit
}

// fileCoverage counts the changed lines of one file that hold statements and are covered,
// and returns the measurable lines that are not.
func fileCoverage(blocks []block, lines []int) (covered, total int, missed []int) {
	for _, line := range lines {
		measurable, hit := lineCoverage(blocks, line)
		if !measurable {
			continue
		}
		total++
		if hit {
			covered++
		} else {
			missed = append(missed, line)
		}
	}
	return covered, total, missed
}

// diffCoverage checks the coverage of the changed lines against the diff floor.
func diffCoverage(cfg config, blocks []block, changed map[string][]int) ([]string, string) {
	byFile := map[string][]block{}
	for _, b := range blocks {
		byFile[b.file] = append(byFile[b.file], b)
	}
	files := make([]string, 0, len(changed))
	for f := range changed {
		files = append(files, f)
	}
	sort.Strings(files)
	covered, total := 0, 0
	var uncovered []string
	for _, f := range files {
		c, t, missed := fileCoverage(byFile[f], changed[f])
		covered += c
		total += t
		if len(missed) > 0 {
			uncovered = append(uncovered, f+":"+ranges(missed))
		}
	}
	got := pct(covered, total)
	summary := fmt.Sprintf("diff coverage: %d of %d changed lines with statements covered (%.1f%%), floor %.0f%%", covered, total, got, cfg.DiffFloor)
	if got >= cfg.DiffFloor {
		return nil, summary
	}
	findings := []string{fmt.Sprintf("T2-diff: %.1f%% of the changed lines are covered, under the floor of %.0f%%; not covered:", got, cfg.DiffFloor)}
	for _, u := range uncovered {
		findings = append(findings, "  "+u)
	}
	return findings, summary
}

// ranges writes sorted line numbers as "3-5,9".
func ranges(lines []int) string {
	var parts []string
	for i := 0; i < len(lines); {
		j := i
		for j+1 < len(lines) && lines[j+1] == lines[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d-%d", lines[i], lines[j]))
		} else {
			parts = append(parts, strconv.Itoa(lines[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

var leakRe = regexp.MustCompile(`goleak\.VerifyTestMain\(`)

// scanTestPackages walks root and returns the packages that have test files and, of those,
// the ones whose tests call goleak.VerifyTestMain.
func scanTestPackages(root string) (hasTests, verified map[string]bool, err error) {
	hasTests = map[string]bool{}
	verified = map[string]bool{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "testdata", "vendor", ".git", ".tools":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(rel)
		hasTests[pkg] = true
		b, err := os.ReadFile(p) //nolint:gosec // a file found by walking the tree of a dev tool
		if err != nil {
			return err
		}
		if leakRe.Match(b) {
			verified[pkg] = true
		}
		return nil
	})
	return hasTests, verified, err
}

// isolationCmd finds test packages that have no goleak check and no listed exemption (T6).
func isolationCmd(args []string, out io.Writer) ([]string, string, error) {
	fl := flag.NewFlagSet("isolation", flag.ContinueOnError)
	fl.SetOutput(out)
	cfgPath := fl.String("config", "tools/testframe/coverage.json", "floors and exemptions")
	root := fl.String("root", ".", "the module root")
	if err := fl.Parse(args); err != nil {
		return nil, "", err
	}
	cfg, err := readConfig(*cfgPath)
	if err != nil {
		return nil, "", err
	}
	hasTests, verified, err := scanTestPackages(*root)
	if err != nil {
		return nil, "", err
	}
	pkgs := make([]string, 0, len(hasTests))
	for p := range hasTests {
		pkgs = append(pkgs, p)
	}
	sort.Strings(pkgs)
	var findings []string
	for _, p := range pkgs {
		if !verified[p] && !listed(cfg.Isolation, p) {
			findings = append(findings, fmt.Sprintf("T6-leak %s: has tests but no TestMain calling goleak.VerifyTestMain (03#6 T6)", p))
		}
	}
	return findings, fmt.Sprintf("isolation: %d test packages, %d exempt with a reason, %d without the leak check",
		len(pkgs), len(cfg.Isolation), len(findings)), nil
}
