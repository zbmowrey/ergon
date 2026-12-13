// Command contractlock is the contract lock (09#4 D6; decisions W2-17a and W2-17b): it compares
// the contract a release serves with the tree's, REST's openapi.yaml and MCP's tools/list golden,
// names every break (05#16, 04#12), and fails a break that comes with no breaking-change commit
// (S-09 criterion 3, DOD-S-15). tools/contractlock/lock.sh gives it the release and the commits.
//
//	contractlock check -base DIR [-head DIR] [-messages FILE]
//
// DIR is a tree holding docs/openapi.yaml and internal/mcp/testdata/tools_list.golden.jsonl; FILE
// holds the commit messages since the base, NUL-separated (git log -z). Exit 0: no break, or every
// break named by a breaking-change commit. 1: a break and no such commit. 2: "scan failed".
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The contract's two files, from a tree's root.
const (
	restFile = "docs/openapi.yaml"
	mcpFile  = "internal/mcp/testdata/tools_list.golden.jsonl"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout)) }

func run(args []string, w io.Writer) int {
	if len(args) == 0 || args[0] != "check" {
		_, _ = fmt.Fprintln(w, "contract-lock: scan failed (usage: contractlock check -base DIR [-head DIR] [-messages FILE])")
		return 2
	}
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(w)
	base := fs.String("base", "", "the release's tree")
	head := fs.String("head", ".", "the tree to check")
	msgs := fs.String("messages", "", "the commit messages since the base, NUL-separated")
	if err := fs.Parse(args[1:]); err != nil || *base == "" {
		_, _ = fmt.Fprintln(w, "contract-lock: scan failed (-base is required)")
		return 2
	}
	breaks, err := compare(*base, *head)
	if err != nil {
		_, _ = fmt.Fprintf(w, "contract-lock: scan failed (%v)\n", err)
		return 2
	}
	var messages []string
	if *msgs != "" {
		b, rerr := os.ReadFile(*msgs) // #nosec G304 -- the path is a flag of a developer tool
		if rerr != nil {
			_, _ = fmt.Fprintf(w, "contract-lock: scan failed (%v)\n", rerr)
			return 2
		}
		messages = strings.Split(string(b), "\x00")
	}
	return verdict(w, breaks, messages)
}

// verdict prints the breaks and decides: a break passes only when a commit since the base marks
// a breaking change, which also makes release-please propose the right version (DOD-R-2).
func verdict(w io.Writer, breaks, messages []string) int {
	if len(breaks) == 0 {
		_, _ = fmt.Fprintln(w, "contract-lock: no break against the base")
		return 0
	}
	by := ""
	for _, m := range messages {
		if breaking(m) {
			by, _, _ = strings.Cut(strings.TrimSpace(m), "\n")
			break
		}
	}
	for _, b := range breaks {
		_, _ = fmt.Fprintln(w, map[bool]string{true: "D6-breaking: ", false: "breaking: "}[by == ""]+b)
	}
	if by != "" {
		_, _ = fmt.Fprintf(w, "contract-lock: %d break(s), named by the breaking-change commit %q\n", len(breaks), by)
		return 0
	}
	_, _ = fmt.Fprintf(w, "contract-lock: %d break(s) and no breaking-change commit since the base: mark the change feat!: (or a BREAKING CHANGE: footer) and say in the changelog what a client must do\n", len(breaks))
	return 1
}

// header is a Conventional Commits header marking a breaking change: a "!" before the colon.
var header = regexp.MustCompile(`^[a-z]+(\([^)]*\))?!: `)

// breaking is whether a commit message marks a breaking change, in its header or a footer.
func breaking(msg string) bool {
	msg = strings.TrimSpace(msg)
	for line := range strings.Lines(msg) {
		if strings.HasPrefix(line, "BREAKING CHANGE: ") || strings.HasPrefix(line, "BREAKING-CHANGE: ") {
			return true
		}
	}
	return header.MatchString(msg)
}

// compare is every break from the base tree's contract to the head tree's.
func compare(base, head string) ([]string, error) {
	var out []string
	for _, f := range []struct {
		path, label string
		diff        func(b, h []byte) ([]string, error)
	}{{restFile, "REST", restBreaks}, {mcpFile, "MCP", mcpBreaks}} {
		b, err := os.ReadFile(filepath.Join(base, f.path)) // #nosec G304 -- the tree is a flag of a developer tool
		if err != nil {
			return nil, err
		}
		h, err := os.ReadFile(filepath.Join(head, f.path)) // #nosec G304 -- the tree is a flag of a developer tool
		if err != nil {
			return nil, err
		}
		found, err := f.diff(b, h)
		if err != nil {
			return nil, err
		}
		for _, x := range found {
			out = append(out, f.label+" "+x)
		}
	}
	return out, nil
}
