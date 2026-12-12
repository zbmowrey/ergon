// Command privatescan fails when a file holds an entry of the private list.
//
// The list is kept outside the repository and read at run time (D-19, S-21). A
// finding names the file and the line, never the value or the entry. A list that
// cannot be read, or has no entries, is a failure, not a pass.
//
// Usage:
//
//	privatescan [-list path] [-exceptions path] [path ...]
//
// The list path comes from -list, else from ERGON_PRIVATE_LIST. Paths default to
// ".". Directories are walked; .git is skipped. Exit 0 clean, 1 findings, 2 error.
//
// The exceptions file is public (it is committed). Its "allow <regexp>" lines name
// text that is taken out of a line before the list is matched, such as GitHub's
// noreply addresses (decision PS-b). Its "history-through" line is read by the
// history recipe, not here.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	exitClean    = 0
	exitFindings = 1
	exitError    = 2
	regexPrefix  = "re:"
	listEnvVar   = "ERGON_PRIVATE_LIST"
	allowKey     = "allow"
	historyKey   = "history-through"
)

// rules are the list's entries and the public allow patterns.
type rules struct {
	matchers []matcher
	allows   []*regexp.Regexp
}

// hit reports whether a line holds an entry once the allowed text is taken out. Every allow
// pattern is matched against the line as it was read, so the patterns do not depend on their
// order in the file (PS-g: the name rule needs the noreply address the PS-b rule would remove).
func (r rules) hit(line []byte) bool {
	lower := bytes.ToLower(line)
	masked := bytes.Clone(lower)
	for _, allow := range r.allows {
		blank(masked, allow.FindAllIndex(lower, -1))
	}
	for _, m := range r.matchers {
		if m.matches(masked) {
			return true
		}
	}
	return false
}

// blank overwrites each span of line with spaces.
func blank(line []byte, spans [][]int) {
	for _, span := range spans {
		for i := span[0]; i < span[1]; i++ {
			line[i] = ' '
		}
	}
}

// matcher reports whether a lower-cased line holds one private entry.
type matcher struct {
	literal string
	pattern *regexp.Regexp
}

func (m matcher) matches(lowerLine []byte) bool {
	if m.pattern != nil {
		return m.pattern.Match(lowerLine)
	}
	return bytes.Contains(lowerLine, []byte(m.literal))
}

func main() {
	os.Exit(run(os.Args[1:], os.Getenv(listEnvVar), os.Stdout, os.Stderr))
}

func run(args []string, envList string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("privatescan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	listPath := flags.String("list", envList, "path to the private list (default $"+listEnvVar+")")
	exceptionsPath := flags.String("exceptions", "", "path to the public exceptions file (optional)")
	if err := flags.Parse(args); err != nil {
		return exitError
	}
	matchers, err := loadList(*listPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "privatescan: could not read the private list: %v\n", err)
		return exitError
	}
	allows, err := loadExceptions(*exceptionsPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "privatescan: could not read the exceptions: %v\n", err)
		return exitError
	}
	roots := flags.Args()
	if len(roots) == 0 {
		roots = []string{"."}
	}
	skip := absOrEmpty(*listPath)
	findings, files, err := scanRoots(roots, skip, rules{matchers: matchers, allows: allows}, stdout)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "privatescan: scan failed: %v\n", err)
		return exitError
	}
	if findings > 0 {
		_, _ = fmt.Fprintf(stderr, "privatescan: %d finding(s) in %d file(s) scanned\n", findings, files)
		return exitFindings
	}
	_, _ = fmt.Fprintf(stderr, "privatescan: clean, %d file(s) scanned against %d entries\n", files, len(matchers))
	return exitClean
}

// loadList reads the list. Errors name the list's line number, never its text.
func loadList(path string) ([]matcher, error) {
	if path == "" {
		return nil, errors.New("no list given (-list or $" + listEnvVar + ")")
	}
	data, err := os.ReadFile(path) //nolint:gosec // the path is the operator's own list
	if err != nil {
		return nil, errors.New("cannot open the list file")
	}
	var matchers []matcher
	for n, raw := range strings.Split(string(data), "\n") {
		entry := strings.TrimSpace(raw)
		if entry == "" || strings.HasPrefix(entry, "#") {
			continue
		}
		if expr, ok := strings.CutPrefix(entry, regexPrefix); ok {
			re, compileErr := regexp.Compile("(?i)" + expr)
			if compileErr != nil {
				return nil, fmt.Errorf("line %d is not a valid regular expression", n+1)
			}
			matchers = append(matchers, matcher{pattern: re})
			continue
		}
		matchers = append(matchers, matcher{literal: strings.ToLower(entry)})
	}
	if len(matchers) == 0 {
		return nil, errors.New("the list has no entries")
	}
	return matchers, nil
}

// loadExceptions reads the allow patterns of the exceptions file; no path means none.
func loadExceptions(path string) ([]*regexp.Regexp, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // the path is the repository's own file
	if err != nil {
		return nil, errors.New("cannot open the exceptions file")
	}
	var allows []*regexp.Regexp
	for n, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		value = strings.TrimSpace(value)
		switch {
		case key == historyKey && value != "":
		case key == allowKey && value != "":
			re, compileErr := regexp.Compile("(?i)" + value)
			if compileErr != nil {
				return nil, fmt.Errorf("line %d is not a valid regular expression", n+1)
			}
			allows = append(allows, re)
		default:
			return nil, fmt.Errorf("line %d is neither %q nor %q with a value", n+1, allowKey, historyKey)
		}
	}
	return allows, nil
}

// absOrEmpty returns the absolute form of path, or "" when it cannot be made absolute.
func absOrEmpty(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return abs
}

// scanRoots scans every regular file under roots except skip, and returns the number of
// findings and of files scanned.
func scanRoots(roots []string, skip string, list rules, out io.Writer) (findings, files int, err error) {
	for _, root := range roots {
		f, n, walkErr := scanTree(root, skip, list, out)
		findings += f
		files += n
		if walkErr != nil {
			return findings, files, walkErr
		}
	}
	return findings, files, nil
}

// scanTree scans every regular file under one root, leaving out .git and the skip path.
func scanTree(root, skip string, list rules, out io.Writer) (findings, files int, err error) {
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walk error) error {
		if walk != nil {
			return walk
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || absOrEmpty(path) == skip {
			return nil
		}
		found, scanErr := scanFile(path, list, out)
		if scanErr != nil {
			return scanErr
		}
		files++
		findings += found
		return nil
	})
	return findings, files, err
}

// scanFile prints one "path:line" per line that holds any entry.
func scanFile(path string, list rules, out io.Writer) (int, error) {
	data, err := os.ReadFile(path) //nolint:gosec // scanning the given tree is the point
	if err != nil {
		return 0, err
	}
	found := 0
	for n, line := range bytes.Split(data, []byte("\n")) {
		if list.hit(line) {
			_, _ = fmt.Fprintf(out, "%s:%d: private string\n", path, n+1)
			found++
		}
	}
	return found, nil
}
