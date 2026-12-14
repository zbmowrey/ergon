package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// gremlinsReport writes a report shaped like gremlins' unleash -o, one mutant per status given,
// all in pkg/f.go, and returns its path.
func gremlinsReport(t *testing.T, dir, name string, pkgs map[string][]string) string {
	t.Helper()
	var files []string
	for pkg, statuses := range pkgs {
		var ms []string
		for i, s := range statuses {
			ms = append(ms, fmt.Sprintf(`{"id":"%s/f.go:F:CONDITIONALS_NEGATION#%d","type":"CONDITIONALS_NEGATION","status":"%s","line":%d,"column":1}`, pkg, i+1, s, i+1))
		}
		files = append(files, `{"file_name":"f.go","mutations":[`+strings.Join(ms, ",")+`]}`)
	}
	write(t, dir, name, `{"go_module":"example.com/m","files":[`+strings.Join(files, ",")+`],"mutants_killed":0}`)
	return filepath.Join(dir, name)
}

func mutation(args ...string) (int, string) {
	var out bytes.Buffer
	code := run(append([]string{"mutation"}, args...), &out)
	return code, out.String()
}

// The canary of 03#7 for T3: one package under its floor fails the run, though the run's total
// (7 killed of 9, 78%) is above it, and the finding names the package and its LIVED mutants.
func TestAPackageUnderTheEfficacyFloorFails(t *testing.T) {
	dir := t.TempDir()
	r := gremlinsReport(t, dir, "r.json", map[string][]string{
		"internal/strong": {"KILLED", "KILLED", "KILLED", "KILLED", "KILLED", "KILLED", "NOT COVERED"},
		"internal/weak":   {"KILLED", "LIVED", "LIVED", "TIMED OUT", "NOT VIABLE"},
		"internal/bare":   {"NOT COVERED", "NOT COVERED"},
	})
	code, out := mutation("--threshold-efficacy", "70", r)
	want := "T3-package internal/weak: efficacy 33.3% (1 killed, 2 lived), under the floor of 70%; lived: internal/weak/f.go:2, internal/weak/f.go:3"
	if code != 1 || !strings.Contains(out, want) || strings.Contains(out, "internal/strong:") ||
		!strings.Contains(out, "mutation: 2 packages held to the 70% efficacy floor, 1 finding(s)") {
		t.Fatalf("want one T3-package finding, got exit %d:\n%s", code, out)
	}
}

func TestEveryPackageAtTheFloorPasses(t *testing.T) {
	dir := t.TempDir()
	a := gremlinsReport(t, dir, "a.json", map[string][]string{"internal/a": {"KILLED", "LIVED"}})
	b := gremlinsReport(t, dir, "b.json", map[string][]string{"internal/b": {"KILLED"}})
	if code, out := mutation("--threshold-efficacy", "50", a, b); code != 0 || !strings.Contains(out, "2 packages held") {
		t.Fatalf("want a pass, got exit %d:\n%s", code, out)
	}
}

func TestAFindingNamesTenLivedMutantsAtMost(t *testing.T) {
	dir := t.TempDir()
	r := gremlinsReport(t, dir, "r.json", map[string][]string{"p": strings.Fields(strings.Repeat("LIVED ", 12))})
	code, out := mutation("--threshold-efficacy", "70", r)
	if code != 1 || !strings.Contains(out, "p/f.go:10 and 2 more") || strings.Contains(out, "p/f.go:11") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestMutationThatCannotRunFailsAsCheckFailed(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "bad.json", "not json")
	write(t, dir, "empty.json", `{"files":[]}`)
	good := gremlinsReport(t, dir, "good.json", map[string][]string{"p": {"KILLED"}})
	cases := map[string][]string{
		"no report":   {"--threshold-efficacy", "70"},
		"no floor":    {good},
		"floor > 100": {"--threshold-efficacy", "101", good},
		"bad flag":    {"-nope", good},
		"absent":      {"--threshold-efficacy", "70", filepath.Join(dir, "absent.json")},
		"not json":    {"--threshold-efficacy", "70", filepath.Join(dir, "bad.json")},
		"no files":    {"--threshold-efficacy", "70", filepath.Join(dir, "empty.json")},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if code, out := mutation(args...); code != 2 || !strings.Contains(out, "check failed") {
				t.Fatalf("want exit 2 check failed, got %d:\n%s", code, out)
			}
		})
	}
}

// G10's ratchet: a package's raised floor holds it above packageFloor; a floor for a package
// with no measured statements is stale.
func TestARaisedPackageFloorHoldsThePackage(t *testing.T) {
	raised := strings.Replace(cfg, `"diffFloor": 90,`, `"diffFloor": 90, "packageFloors": {"p": 100, "gone": 95},`, 1)
	dir := repo(t, raised)
	profile(t, dir, 1)
	code, out := coverage(t, dir)
	if code != 1 || !strings.Contains(out, "T2-floor gone:") || strings.Contains(out, "T2-package") ||
		!strings.Contains(out, "(2 with a raised floor)") {
		t.Fatalf("want only T2-floor gone, got exit %d:\n%s", code, out)
	}
	dir = repo(t, strings.Replace(raised, `, "gone": 95`, "", 1))
	profile(t, dir, 0)
	write(t, dir, "cover.out", "mode: atomic\n"+mod+"/p/p.go:3.14,5.2 9 1\n"+mod+"/p/p.go:7.14,9.2 1 0\n")
	code, out = coverage(t, dir)
	if code != 1 || !strings.Contains(out, "T2-package p: 90.0% of 10 statements covered, under the floor of 100%") {
		t.Fatalf("want T2-package under the raised floor, got exit %d:\n%s", code, out)
	}
}

func TestReadConfigRefusesARaisedFloorOutOfRange(t *testing.T) {
	dir := t.TempDir()
	for name, floors := range map[string]string{"under packageFloor": `{"p": 79}`, "over 100": `{"p": 101}`} {
		write(t, dir, "c.json", strings.Replace(cfg, `"diffFloor": 90,`, `"diffFloor": 90, "packageFloors": `+floors+`,`, 1))
		if _, err := readConfig(filepath.Join(dir, "c.json")); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
