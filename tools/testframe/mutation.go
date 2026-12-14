package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

// The statuses of a gremlins mutant that efficacy counts (gremlins' own definition: KILLED over
// KILLED plus LIVED). NOT COVERED, NOT VIABLE, TIMED OUT, SKIPPED and RUNNABLE are left out.
const (
	mutantKilled = "KILLED"
	mutantLived  = "LIVED"
)

// livedShown caps the LIVED mutants a finding names; gremlins' own log lists them all.
const livedShown = 10

// mutationReport is the part of gremlins' machine-readable report (unleash -o) the check reads.
type mutationReport struct {
	Files []struct {
		Mutations []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Line   int    `json:"line"`
		} `json:"mutations"`
	} `json:"files"`
}

// mutantTally counts one package's mutants that efficacy counts, and where the LIVED ones are.
type mutantTally struct {
	killed int
	lived  []string // file:line
}

func (t mutantTally) efficacy() float64 {
	return pct(t.killed, t.killed+len(t.lived))
}

// readMutationReport adds one report's KILLED and LIVED mutants to tallies, by package. A
// mutant's id starts with its file's path from the module root ("internal/x/f.go:Func:TYPE#1").
func readMutationReport(p string, tallies map[string]*mutantTally) error {
	b, err := os.ReadFile(p) // #nosec G304 -- the path is an argument of a developer tool
	if err != nil {
		return err
	}
	var r mutationReport
	if err := json.Unmarshal(b, &r); err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	if len(r.Files) == 0 {
		return fmt.Errorf("%s holds no mutated file", p)
	}
	for _, f := range r.Files {
		for _, m := range f.Mutations {
			countMutant(tallies, m.ID, m.Status, m.Line)
		}
	}
	return nil
}

// countMutant adds one mutant to its package's tally when efficacy counts its status.
func countMutant(tallies map[string]*mutantTally, id, status string, line int) {
	file, _, ok := strings.Cut(id, ":")
	if !ok || status != mutantKilled && status != mutantLived {
		return
	}
	pkg := path.Dir(file)
	if tallies[pkg] == nil {
		tallies[pkg] = &mutantTally{}
	}
	if status == mutantKilled {
		tallies[pkg].killed++
		return
	}
	tallies[pkg].lived = append(tallies[pkg].lived, fmt.Sprintf("%s:%d", file, line))
}

// mutationCmd holds every package of the reports to the efficacy floor on its own (T3), so a
// weak package cannot hide behind a strong one in the run's total. A package with no KILLED or
// LIVED mutant has no efficacy and is skipped.
func mutationCmd(args []string, out io.Writer) ([]string, string, error) {
	fl := flag.NewFlagSet("mutation", flag.ContinueOnError)
	fl.SetOutput(out)
	floor := fl.Float64("threshold-efficacy", 0, "the efficacy floor, in percent, that every package must reach")
	if err := fl.Parse(args); err != nil {
		return nil, "", err
	}
	if *floor <= 0 || *floor > 100 || fl.NArg() == 0 {
		return nil, "", fmt.Errorf("usage: testframe mutation --threshold-efficacy <1-100> <gremlins report.json>")
	}
	tallies := map[string]*mutantTally{}
	for _, p := range fl.Args() {
		if err := readMutationReport(p, tallies); err != nil {
			return nil, "", err
		}
	}
	names := make([]string, 0, len(tallies))
	for p := range tallies {
		names = append(names, p)
	}
	sort.Strings(names)
	var findings []string
	for _, p := range names {
		t := tallies[p]
		got := t.efficacy()
		if got >= *floor {
			continue
		}
		lived := t.lived
		more := ""
		if len(lived) > livedShown {
			more = fmt.Sprintf(" and %d more", len(lived)-livedShown)
			lived = lived[:livedShown]
		}
		findings = append(findings, fmt.Sprintf("T3-package %s: efficacy %.1f%% (%d killed, %d lived), under the floor of %.0f%%; lived: %s%s",
			p, got, t.killed, len(t.lived), *floor, strings.Join(lived, ", "), more))
	}
	return findings, fmt.Sprintf("mutation: %d packages held to the %.0f%% efficacy floor, %d finding(s)",
		len(names), *floor, len(findings)), nil
}
