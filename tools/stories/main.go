// Command stories runs the two story checks of docs/11-roadmap.md section 4.4.
//
// Story-id traceability (DOR-3, DOD-P-1): every story in the four story files appears once in
// the traceability table with a phase; no story depends on a story of a later phase, except
// those listed as exceptions; a phase is marked done only when each of its stories is done.
//
// Criterion-to-test match (DOD-S-7): every numbered criterion of a story marked "in work" or
// "done" has a test whose name carries the story id and criterion number (C04_AC2), and no test
// names a criterion that does not exist. A criterion whose proof lies outside this repository (the
// cluster's backups, say) may instead have a row in the traceability file's table of outside
// proofs, which names the proof and the decision that accepts it (decision ERG-1975b).
//
// Each finding starts with its rule id. Exit status: 0 clean, 1 findings, 2 the check could not
// run (a file is missing or unreadable), which is never read as a pass.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// storyFiles returns the four story files, in the order findings are reported.
func storyFiles() []string {
	return []string{"producer.md", "consumer.md", "observer.md", "system.md"}
}

const traceFile = "traceability.md"

// Story statuses in the traceability table. Empty means not started.
const (
	statusInWork = "in work"
	statusDone   = "done"
)

var (
	headingRe  = regexp.MustCompile(`^### ([PCOS]-\d{2}) · `)
	storyIDRe  = regexp.MustCompile(`\b[PCOS]-\d{2}\b`)
	criteriaRe = regexp.MustCompile(`^(\d+)\. `)
	phaseRe    = regexp.MustCompile(`^([1-9])(?: \(from ([1-9])\))?$`)
	refRe      = regexp.MustCompile(`([PCOS])(\d{2})_AC(\d+)`)
	goTestRe   = regexp.MustCompile(`^func (?:Test|Fuzz|Example|Benchmark)\w*`)
	goRunRe    = regexp.MustCompile(`\.Run\(\s*"[^"]*"`)
	tsTestRe   = regexp.MustCompile("\\b(?:it|test|describe)(?:\\.\\w+)*\\(\\s*['\"`][^'\"`]*")
	pyTestRe   = regexp.MustCompile(`^\s*(?:async\s+)?def test\w*`)
)

// story is one story as its file defines it.
type story struct {
	id       string
	file     string
	line     int
	deps     []string
	criteria int
}

// row is one story's row in the traceability table.
type row struct {
	line   int
	phase  int
	status string
}

// finding is one rule broken, at a place.
type finding struct {
	rule  string
	place string
	msg   string
}

// String renders a finding as its rule id, place and message.
func (f finding) String() string { return f.rule + " " + f.place + ": " + f.msg }

// errCannotRun marks a failure to read the inputs, as opposed to a finding.
var errCannotRun = errors.New("cannot run")

// main runs the checks on the real arguments and exits with their status.
func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

// run parses args, runs the checks, writes the report to out and returns the exit status.
func run(args []string, out io.Writer) int {
	fl := flag.NewFlagSet("stories", flag.ContinueOnError)
	fl.SetOutput(out)
	docs := fl.String("docs", "docs/requirements", "the folder holding the story files and traceability.md")
	tests := fl.String("tests", ".", "the tree whose test files are matched to criteria")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	findings, err := check(*docs, *tests)
	if err != nil {
		_, _ = fmt.Fprintf(out, "stories: check failed (%v)\n", err)
		return 2
	}
	for _, f := range findings {
		_, _ = fmt.Fprintln(out, f)
	}
	if len(findings) > 0 {
		_, _ = fmt.Fprintf(out, "stories: %d finding(s)\n", len(findings))
		return 1
	}
	_, _ = fmt.Fprintln(out, "stories: traceability and criterion-to-test match clean")
	return 0
}

// check reads the story files, the table and the test names, and returns every finding.
func check(docs, tests string) ([]finding, error) {
	stories, order, err := readStories(docs)
	if err != nil {
		return nil, err
	}
	tr := filepath.Join(docs, traceFile)
	lines, err := readLines(tr)
	if err != nil {
		return nil, err
	}
	rows, findings, err := readTable(tr, lines, stories)
	if err != nil {
		return nil, err
	}
	phases, exceptions, err := readStatus(tr, lines)
	if err != nil {
		return nil, err
	}
	findings = append(findings, traceability(tr, traceInput{stories, order, rows, phases, exceptions})...)
	refs, err := testRefs(tests)
	if err != nil {
		return nil, err
	}
	outside, outsideFindings := outsideProofs(tr, lines)
	findings = append(findings, outsideFindings...)
	findings = append(findings, criteria(stories, order, rows, append(refs, outside...))...)
	return findings, nil
}

// readLines returns the lines of a file; a file that cannot be read is errCannotRun.
func readLines(path string) ([]string, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the path is a flag of a developer tool
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCannotRun, err)
	}
	return strings.Split(string(b), "\n"), nil
}

// readStories parses the four story files: headings, "Depends on:" lines and numbered criteria.
func readStories(docs string) (map[string]*story, []string, error) {
	stories := map[string]*story{}
	var order []string
	for _, name := range storyFiles() {
		path := filepath.Join(docs, name)
		lines, err := readLines(path)
		if err != nil {
			return nil, nil, err
		}
		order, err = parseStoryFile(path, lines, stories, order)
		if err != nil {
			return nil, nil, err
		}
	}
	return stories, order, nil
}

// parseStoryFile adds the stories of one file to stories and order, and returns the new order.
func parseStoryFile(path string, lines []string, stories map[string]*story, order []string) ([]string, error) {
	var cur *story
	inCriteria := false
	for i, l := range lines {
		if m := headingRe.FindStringSubmatch(l); m != nil {
			if prev, dup := stories[m[1]]; dup {
				return nil, fmt.Errorf("%w: %s is defined twice (%s:%d and %s:%d)",
					errCannotRun, m[1], prev.file, prev.line, path, i+1)
			}
			cur = &story{id: m[1], file: path, line: i + 1}
			stories[m[1]] = cur
			order = append(order, m[1])
			inCriteria = false
			continue
		}
		if strings.HasPrefix(l, "#") {
			cur = nil
			continue
		}
		if cur != nil {
			inCriteria = applyStoryLine(cur, l, inCriteria)
		}
	}
	return order, nil
}

// applyStoryLine records one line of a story's body and returns whether the criteria list is open.
func applyStoryLine(cur *story, l string, inCriteria bool) bool {
	switch {
	case strings.HasPrefix(l, "Depends on:"):
		dep, _, _ := strings.Cut(strings.TrimPrefix(l, "Depends on:"), "Docs:")
		cur.deps = storyIDRe.FindAllString(dep, -1)
	case strings.TrimSpace(l) == "Acceptance criteria":
		return true
	case inCriteria:
		if m := criteriaRe.FindStringSubmatch(l); m != nil {
			n, _ := strconv.Atoi(m[1])
			cur.criteria = max(cur.criteria, n)
		}
	}
	return inCriteria
}

// cells splits a Markdown table row into trimmed cells.
func cells(l string) []string {
	l = strings.TrimSpace(l)
	l = strings.TrimSuffix(strings.TrimPrefix(l, "|"), "|")
	parts := strings.Split(l, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// tableHeader finds the header row of the story table and the Phase and Status columns.
// It returns -1 for the row when there is no such table.
func tableHeader(lines []string) (start, phaseCol, statusCol int) {
	start, phaseCol, statusCol = -1, -1, -1
	for i, l := range lines {
		c := cells(l)
		if len(c) < 2 || c[0] != "Story" || c[1] != "Title" {
			continue
		}
		for j, h := range c {
			switch {
			case strings.HasPrefix(h, "Phase"):
				phaseCol = j
			case h == "Status":
				statusCol = j
			}
		}
		return i, phaseCol, statusCol
	}
	return start, phaseCol, statusCol
}

// parseRow reads one table row of a known story (cols are its Phase and Status columns): its phase and status, with the findings they raise.
func parseRow(id string, c []string, place string, line int, cols [2]int) (row, []finding) {
	phaseCol, statusCol := cols[0], cols[1]
	var findings []finding
	r := row{line: line}
	if phaseCol < len(c) {
		if m := phaseRe.FindStringSubmatch(c[phaseCol]); m != nil {
			r.phase, _ = strconv.Atoi(m[1])
			if from, _ := strconv.Atoi(m[2]); from >= r.phase {
				findings = append(findings, finding{"TR-3", place, fmt.Sprintf("%s starts in phase %d, not before its phase %d", id, from, r.phase)})
			}
		}
	}
	if r.phase == 0 {
		findings = append(findings, finding{"TR-3", place, id + " has no phase (want a number from 1 to 9, optionally \"(from N)\")"})
	}
	if statusCol < len(c) {
		r.status = c[statusCol]
	}
	if r.status != "" && r.status != statusInWork && r.status != statusDone {
		findings = append(findings, finding{"TR-5", place, fmt.Sprintf("%s has status %q (want empty, %q or %q)", id, r.status, statusInWork, statusDone)})
	}
	return r, findings
}

// readTable reads the table whose header starts "| Story | Title |" and has Phase and Status columns.
func readTable(path string, lines []string, stories map[string]*story) (map[string]row, []finding, error) {
	start, phaseCol, statusCol := tableHeader(lines)
	if start < 0 || phaseCol < 0 || statusCol < 0 {
		return nil, nil, fmt.Errorf("%w: %s has no story table with Phase and Status columns", errCannotRun, path)
	}
	rows := map[string]row{}
	var findings []finding
	for i := start + 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
		c := cells(lines[i])
		place := fmt.Sprintf("%s:%d", path, i+1)
		id := c[0]
		if _, ok := stories[id]; !ok {
			findings = append(findings, finding{"TR-2", place, id + " is in the table but in no story file"})
			continue
		}
		if prev, dup := rows[id]; dup {
			findings = append(findings, finding{"TR-2", place, fmt.Sprintf("%s appears twice in the table (first at line %d)", id, prev.line)})
			continue
		}
		r, found := parseRow(id, c, place, i+1, [2]int{phaseCol, statusCol})
		findings = append(findings, found...)
		rows[id] = r
	}
	return rows, findings, nil
}

// readStatus reads the two tables of the status section: phases ("| Phase | Status |") and
// dependency exceptions ("| Story | Depends on | Decision |").
func readStatus(path string, lines []string) (map[int]string, map[[2]string]bool, error) {
	phases := map[int]string{}
	exceptions := map[[2]string]bool{}
	var table string
	for _, l := range lines {
		c := cells(l)
		switch {
		case !strings.HasPrefix(strings.TrimSpace(l), "|"):
			table = ""
		case len(c) == 2 && c[0] == "Phase" && c[1] == "Status":
			table = "phases"
		case len(c) == 3 && c[0] == "Story" && c[1] == "Depends on":
			table = "exceptions"
		case strings.HasPrefix(c[0], "---"):
		case table == "phases":
			n, err := parsePhaseRow(c)
			if err != nil {
				return nil, nil, fmt.Errorf("%w: %s: bad phase row %q", errCannotRun, path, l)
			}
			phases[n] = c[1]
		case table == "exceptions":
			exceptions[[2]string{c[0], c[1]}] = true
		}
	}
	if len(phases) == 0 {
		return nil, nil, fmt.Errorf("%w: %s has no \"| Phase | Status |\" table", errCannotRun, path)
	}
	return phases, exceptions, nil
}

// parsePhaseRow reads a row of the phases table: the phase number, with status open or done.
func parsePhaseRow(c []string) (int, error) {
	n, err := strconv.Atoi(c[0])
	if err != nil || (c[1] != "open" && c[1] != statusDone) {
		return 0, errors.New("bad phase row")
	}
	return n, nil
}

// outsideProofs reads the table "| Criterion | Proof outside this repository | Decision |": each row
// stands in for the test of one criterion. A row that does not name exactly one criterion, its proof
// and its decision proves nothing (CT-3).
func outsideProofs(path string, lines []string) ([]ref, []finding) {
	var refs []ref
	var findings []finding
	inTable := false
	for i, l := range lines {
		c := cells(l)
		switch {
		case !strings.HasPrefix(strings.TrimSpace(l), "|"):
			inTable = false
		case len(c) == 3 && c[0] == "Criterion" && c[1] == "Proof outside this repository" && c[2] == "Decision":
			inTable = true
		case !inTable || strings.HasPrefix(c[0], "---"):
		default:
			place := fmt.Sprintf("%s:%d", path, i+1)
			named := refsIn(c[0], place)
			if len(c) != 3 || len(named) != 1 || c[1] == "" || c[2] == "" {
				findings = append(findings, finding{"CT-3", place, fmt.Sprintf("the outside proof of %q needs one criterion (S18_AC1), its proof and its decision", c[0])})
				continue
			}
			refs = append(refs, named...)
		}
	}
	return refs, findings
}

// traceInput is everything the traceability rules read: the stories (in file order), their
// table rows, the phase statuses and the listed dependency exceptions.
type traceInput struct {
	stories    map[string]*story
	order      []string
	rows       map[string]row
	phases     map[int]string
	exceptions map[[2]string]bool
}

// traceability applies rules TR-1, TR-4 and TR-6 to every story.
func traceability(path string, in traceInput) []finding {
	stories, rows, phases, exceptions := in.stories, in.rows, in.phases, in.exceptions
	var findings []finding
	for _, id := range in.order {
		s := stories[id]
		place := fmt.Sprintf("%s:%d", s.file, s.line)
		r, ok := rows[id]
		if !ok {
			findings = append(findings, finding{"TR-1", place, id + " is not in the traceability table"})
			continue
		}
		for _, d := range s.deps {
			dr, ok := rows[d]
			switch {
			case stories[d] == nil:
				findings = append(findings, finding{"TR-4", place, id + " depends on " + d + ", which no story file defines"})
			case ok && r.phase > 0 && dr.phase > r.phase && !exceptions[[2]string{id, d}]:
				findings = append(findings, finding{"TR-4", place, fmt.Sprintf("%s (phase %d) depends on %s (phase %d), a later phase, and is not a listed exception", id, r.phase, d, dr.phase)})
			}
		}
		if phases[r.phase] == statusDone && r.status != statusDone {
			findings = append(findings, finding{"TR-6", fmt.Sprintf("%s:%d", path, r.line), fmt.Sprintf("phase %d is marked done but %s is not done", r.phase, id)})
		}
	}
	return findings
}

// ref is one criterion a test names, and where.
type ref struct {
	story     string
	criterion int
	place     string
}

// testRefs walks the tree for Go, TypeScript and Python test files and returns every criterion
// that a test's name carries: Go test functions and t.Run names, it/test/describe names, and
// Python test functions (the deploy scripts' unittest files, test_*.py).
func testRefs(root string) ([]ref, error) {
	var refs []ref
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "testdata", "vendor", ".git", ".tools":
				if path != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		name := d.Name()
		var nameRes []*regexp.Regexp
		switch {
		case strings.HasSuffix(name, "_test.go"):
			nameRes = []*regexp.Regexp{goTestRe, goRunRe}
		case isTSTest(name):
			nameRes = []*regexp.Regexp{tsTestRe}
		case strings.HasPrefix(name, "test_") && strings.HasSuffix(name, ".py"):
			nameRes = []*regexp.Regexp{pyTestRe}
		default:
			return nil
		}
		found, err := fileRefs(path, nameRes)
		refs = append(refs, found...)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCannotRun, err)
	}
	return refs, nil
}

// isTSTest reports whether name is a TypeScript test file.
func isTSTest(name string) bool {
	for _, suffix := range []string{".test.ts", ".test.tsx", ".spec.ts", ".spec.tsx"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// fileRefs returns the criterion references that the test names in one file carry.
func fileRefs(path string, nameRes []*regexp.Regexp) ([]ref, error) {
	f, err := os.Open(path) // #nosec G304 -- a file found by walking the tree
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var refs []ref
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		for _, re := range nameRes {
			for _, name := range re.FindAllString(sc.Text(), -1) {
				refs = append(refs, refsIn(name, fmt.Sprintf("%s:%d", path, n))...)
			}
		}
	}
	return refs, sc.Err()
}

// refsIn returns the criterion references in a test name. "S21_AC1" counts when it starts a word
// (TestS21_AC1, "S21_AC1 refuses", Test_S21_AC1) and is not part of a longer id: no capital letter
// or digit before it (TestXS21_AC1), no digit after it.
func refsIn(name, place string) []ref {
	var refs []ref
	for _, m := range refRe.FindAllStringSubmatchIndex(name, -1) {
		if m[0] > 0 && isUpperOrDigit(name[m[0]-1]) || m[1] < len(name) && name[m[1]] >= '0' && name[m[1]] <= '9' {
			continue
		}
		n, _ := strconv.Atoi(name[m[6]:m[7]])
		refs = append(refs, ref{story: name[m[2]:m[3]] + "-" + name[m[4]:m[5]], criterion: n, place: place})
	}
	return refs
}

// isUpperOrDigit reports whether b is a capital letter or a digit.
func isUpperOrDigit(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

// testedCriteria records which criteria the references cover, and finds references to criteria
// that do not exist (CT-2).
func testedCriteria(stories map[string]*story, refs []ref) (map[string]map[int]bool, []finding) {
	var findings []finding
	tested := map[string]map[int]bool{}
	for _, r := range refs {
		s, ok := stories[r.story]
		if !ok || r.criterion < 1 || r.criterion > s.criteria {
			findings = append(findings, finding{"CT-2", r.place, fmt.Sprintf("a test or outside proof names %s criterion %d, which does not exist", r.story, r.criterion)})
			continue
		}
		if tested[r.story] == nil {
			tested[r.story] = map[int]bool{}
		}
		tested[r.story][r.criterion] = true
	}
	return tested, findings
}

// criteria applies rules CT-1 and CT-2: every criterion of a story in work or done has a test or an
// outside proof that names it, and neither names a criterion that does not exist.
func criteria(stories map[string]*story, order []string, rows map[string]row, refs []ref) []finding {
	tested, findings := testedCriteria(stories, refs)
	for _, id := range order {
		st := rows[id].status
		if st != statusInWork && st != statusDone {
			continue
		}
		s := stories[id]
		var missing []string
		for n := 1; n <= s.criteria; n++ {
			if !tested[id][n] {
				missing = append(missing, strings.Replace(id, "-", "", 1)+"_AC"+strconv.Itoa(n))
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			findings = append(findings, finding{
				"CT-1", fmt.Sprintf("%s:%d", s.file, s.line),
				fmt.Sprintf("%s is %s but no test is named and no outside proof is listed for criteria %s", id, st, strings.Join(missing, ", ")),
			})
		}
	}
	return findings
}
