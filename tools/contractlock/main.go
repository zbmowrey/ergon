// Command contractlock is the contract lock (09#4 D6; decision W2-17b): it compares the contract
// a release serves with the tree's and names every break (05#16, 04#12). It reads MCP's
// tools/list golden; REST's openapi.yaml follows.
//
//	contractlock check -base DIR [-head DIR]
//
// DIR is a tree holding internal/mcp/testdata/tools_list.golden.jsonl.
// Exit 0: no break. 1: a break. 2: the lock could not run ("scan failed").
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// mcpFile is the MCP contract, from a tree's root.
const mcpFile = "internal/mcp/testdata/tools_list.golden.jsonl"

func main() { os.Exit(run(os.Args[1:], os.Stdout)) }

func run(args []string, w io.Writer) int {
	if len(args) == 0 || args[0] != "check" {
		_, _ = fmt.Fprintln(w, "contract-lock: scan failed (usage: contractlock check -base DIR [-head DIR])")
		return 2
	}
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(w)
	base := fs.String("base", "", "the release's tree")
	head := fs.String("head", ".", "the tree to check")
	if err := fs.Parse(args[1:]); err != nil || *base == "" {
		_, _ = fmt.Fprintln(w, "contract-lock: scan failed (-base is required)")
		return 2
	}
	breaks, err := compare(*base, *head)
	if err != nil {
		_, _ = fmt.Fprintf(w, "contract-lock: scan failed (%v)\n", err)
		return 2
	}
	for _, b := range breaks {
		_, _ = fmt.Fprintln(w, "D6-breaking: "+b)
	}
	if len(breaks) > 0 {
		_, _ = fmt.Fprintf(w, "contract-lock: %d break(s) against the base\n", len(breaks))
		return 1
	}
	_, _ = fmt.Fprintln(w, "contract-lock: no break against the base")
	return 0
}

// compare is every break from the base tree's contract to the head tree's.
func compare(base, head string) ([]string, error) {
	var out []string
	for _, f := range []struct {
		path, label string
		diff        func(b, h []byte) ([]string, error)
	}{{mcpFile, "MCP", mcpBreaks}} {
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
