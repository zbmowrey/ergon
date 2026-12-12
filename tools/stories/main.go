// Command stories runs the two story checks of docs/11-roadmap.md section 4.4.
//
// Story-id traceability (DOR-3, DOD-P-1): every story in the four story files appears once in
// the traceability table with a phase; no story depends on a story of a later phase, except
// those listed as exceptions; a phase is marked done only when each of its stories is done.
//
// Criterion-to-test match (DOD-S-7): every numbered criterion of a story marked "in work" or
// "done" has a test whose name carries the story id and criterion number (C04_AC2), and no test
// names a criterion that does not exist.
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

// storyFiles are the four story files, in the order findings are reported.
var storyFiles = []string{"producer.md", "consumer.md", "observer.md", "system.md"}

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

func (f finding) String() string { return f.rule + " " + f.place + ": " + f.msg }

// errCannotRun marks a failure to read the inputs, as opposed to a finding.
var errCannotRun = errors.New("cannot run")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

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
	findings = append(findings, traceability(tr, stories, order, rows, phases, exceptions)...)
	refs, err := testRefs(tests)
	if err != nil {
		return nil, err
	}
	findings = append(findings, criteria(stories, order, rows, refs)...)
	return findings, nil
}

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
	for _, name := range storyFiles {
		path := filepath.Join(docs, name)
		lines, err := readLines(path)
		if err != nil {
			return nil, nil, err
		}
		var cur *story
		inCriteria := false
		for i, l := range lines {
			if m := headingRe.FindStringSubmatch(l); m != nil {
				if prev, dup := stories[m[1]]; dup {
					return nil, nil, fmt.Errorf("%w: %s is defined twice (%s:%d and %s:%d)",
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
			if cur == nil {
				continue
			}
			switch {
			case strings.HasPrefix(l, "Depends on:"):
				dep, _, _ := strings.Cut(strings.TrimPrefix(l, "Depends on:"), "Docs:")
				cur.deps = storyIDRe.FindAllString(dep, -1)
			case strings.TrimSpace(l) == "Acceptance criteria":
				inCriteria = true
			case inCriteria:
				if m := criteriaRe.FindStringSubmatch(l); m != nil {
					n, _ := strconv.Atoi(m[1])
					if n > cur.criteria {
						cur.criteria = n
					}
				}
			}
		}
	}
	return stories, order, nil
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

// readTable reads the table whose header starts "| Story | Title |" and has Phase and Status columns.
func readTable(path string, lines []string, stories map[string]*story) (map[string]row, []finding, error) {
	start, phaseCol, statusCol := -1, -1, -1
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
		start = i
		break
	}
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
		r := row{line: i + 1}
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
			n, err := strconv.Atoi(c[0])
			if err != nil || (c[1] != "open" && c[1] != statusDone) {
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

func traceability(path string, stories map[string]*story, order []string, rows map[string]row,
	phases map[int]string, exceptions map[[2]string]bool,
) []finding {
	var findings []finding
	for _, id := range order {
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

func isTSTest(name string) bool {
	for _, suffix := range []string{".test.ts", ".test.tsx", ".spec.ts", ".spec.tsx"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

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

func isUpperOrDigit(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func criteria(stories map[string]*story, order []string, rows map[string]row, refs []ref) []finding {
	var findings []finding
	tested := map[string]map[int]bool{}
	for _, r := range refs {
		s, ok := stories[r.story]
		if !ok || r.criterion < 1 || r.criterion > s.criteria {
			findings = append(findings, finding{"CT-2", r.place, fmt.Sprintf("a test names %s criterion %d, which does not exist", r.story, r.criterion)})
			continue
		}
		if tested[r.story] == nil {
			tested[r.story] = map[int]bool{}
		}
		tested[r.story][r.criterion] = true
	}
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
			findings = append(findings, finding{"CT-1", fmt.Sprintf("%s:%d", s.file, s.line),
				fmt.Sprintf("%s is %s but no test is named for criteria %s", id, st, strings.Join(missing, ", "))})
		}
	}
	return findings
}
