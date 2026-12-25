package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture copies testdata/good to a temporary folder and applies one edit: in file, old
// becomes repl. It returns the folder.
func fixture(t *testing.T, file, old, repl string) string {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir("testdata/good", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel("testdata/good", path)
		b, err := os.ReadFile(path) //nolint:gosec // test helper copies a fixture tree it walked itself
		if err != nil {
			return err
		}
		if rel == filepath.FromSlash(file) {
			if !bytes.Contains(b, []byte(old)) {
				t.Fatalf("fixture %s does not contain %q", file, old)
			}
			b = bytes.Replace(b, []byte(old), []byte(repl), 1)
		}
		dst := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o600) //nolint:gosec // test helper writes inside t.TempDir()
	})
	if err != nil {
		t.Fatalf("copy fixture: %v", err)
	}
	return dir
}

func runIn(t *testing.T, dir string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := run([]string{"-docs", filepath.Join(dir, "docs"), "-tests", dir}, &out)
	return code, out.String()
}

func TestTheGoodFixturePasses(t *testing.T) {
	code, out := runIn(t, fixture(t, "docs/producer.md", "", ""))
	if code != 0 || !strings.Contains(out, "clean") {
		t.Fatalf("want a clean pass, got exit %d:\n%s", code, out)
	}
}

// The canaries of 11-roadmap 4.4 and 03#7, and one per other rule. Each must fail with exit 1
// and its rule id, naming the story.
func TestEachCanaryFailsWithItsRule(t *testing.T) {
	cases := []struct {
		name, file, old, new, rule, want string
	}{
		{"a story removed from the table", "docs/traceability.md", "| O-01 | See tasks | must | S | 07#3 |  | 5 |  |\n", "", "TR-1", "O-01 is not in the traceability table"},
		{"a row for a story no file defines", "docs/traceability.md", "| O-01 | See tasks", "| O-09 | See tasks", "TR-2", "O-09 is in the table but in no story file"},
		{"a story twice in the table", "docs/traceability.md", "| S-01 | The README | must | S | 09#8 |  | 1 | done |\n", "| S-01 | The README | must | S | 09#8 |  | 1 | done |\n| S-01 | Again | must | S | 09#8 |  | 1 | done |\n", "TR-2", "S-01 appears twice"},
		{"a story with no phase", "docs/traceability.md", "| 07#3 |  | 5 |", "| 07#3 |  |  |", "TR-3", "O-01 has no phase"},
		{"a start after the phase", "docs/traceability.md", "4 (from 2)", "4 (from 5)", "TR-3", "C-01 starts in phase 5"},
		{"a dependency in a later phase", "docs/consumer.md", "Depends on: P-01", "Depends on: P-01, O-01", "TR-4", "C-01 (phase 4) depends on O-01 (phase 5)"},
		{"a dependency on an unknown story", "docs/consumer.md", "Depends on: P-01", "Depends on: P-77", "TR-4", "C-01 depends on P-77, which no story file defines"},
		{"an unknown status", "docs/traceability.md", "| 2 | in work |", "| 2 | started |", "TR-5", "P-01 has status \"started\""},
		{"a done phase with a story not done", "docs/traceability.md", "| 2 | open |", "| 2 | done |", "TR-6", "phase 2 is marked done but P-01 is not done"},
		{"a done story with one criterion untested", "tests/p01_test.go", "\tt.Run(\"P01_AC2 refuses no words\", func(t *testing.T) {})\n", "", "CT-1", "P-01 is in work but no test is named and no outside proof is listed for criteria P01_AC2"},
		{"a test naming a criterion that does not exist", "web/list.test.tsx", "O01_AC1", "O01_AC4", "CT-2", "a test or outside proof names O-01 criterion 4"},
		{"a Python test naming a criterion that does not exist", "deploy/test_p01.py", "P01_AC1", "P01_AC7", "CT-2", "a test or outside proof names P-01 criterion 7"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := runIn(t, fixture(t, c.file, c.old, c.new))
			if code != 1 || !strings.Contains(out, c.rule+" ") || !strings.Contains(out, c.want) {
				t.Fatalf("want exit 1 with %s %q, got exit %d:\n%s", c.rule, c.want, code, out)
			}
		})
	}
}

func TestAListedExceptionAllowsALaterDependency(t *testing.T) {
	dir := fixture(t, "docs/consumer.md", "Depends on: P-01", "Depends on: P-01, O-01")
	tr := filepath.Join(dir, "docs", "traceability.md")
	b, err := os.ReadFile(tr) //nolint:gosec // path is inside t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tr, append(b, []byte("| C-01 | O-01 | PH-99 |\n")...), 0o600); err != nil { //nolint:gosec // path is inside t.TempDir()
		t.Fatal(err)
	}
	if code, out := runIn(t, dir); code != 0 {
		t.Fatalf("want a pass with the exception listed, got exit %d:\n%s", code, out)
	}
}

// A criterion proven outside the repository counts through its row, and only through a whole one: the
// story below has one criterion and no test.
func TestAnOutsideProofStandsInForATestOnlyWithItsProofAndDecision(t *testing.T) {
	const header = "| Criterion | Proof outside this repository | Decision |"
	cases := []struct {
		name, header, row string
		code              int
		want              string
	}{
		{"a whole row", header, "| S01_AC1 | the daily restore test | PH-99 |", 0, "clean"},
		{"no row", header, "", 1, "CT-1 "},
		{"a row of another table", "| Criterion | Note | Owner |", "| S01_AC1 | to do | somebody |", 1, "CT-1 "},
		{"no proof", header, "| S01_AC1 |  | PH-99 |", 1, "CT-3 "},
		{"no decision", header, "| S01_AC1 | the daily restore test |  |", 1, "CT-3 "},
		{"a story, not a criterion", header, "| S-01 | the daily restore test | PH-99 |", 1, "CT-3 "},
		{"two criteria in one row", header, "| S01_AC1, S01_AC2 | the daily restore test | PH-99 |", 1, "CT-3 "},
		{"a criterion that does not exist", header, "| S01_AC4 | the daily restore test | PH-99 |", 1, "CT-2 "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := fixture(t, "tests/s01_test.go", "TestS01_AC1", "TestTheReadme")
			tr := filepath.Join(dir, "docs", "traceability.md")
			b, err := os.ReadFile(tr) //nolint:gosec // path is inside t.TempDir()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(tr, append(b, []byte("\n"+c.header+"\n|---|---|---|\n"+c.row+"\n")...), 0o600); err != nil { //nolint:gosec // path is inside t.TempDir()
				t.Fatal(err)
			}
			if code, out := runIn(t, dir); code != c.code || !strings.Contains(out, c.want) {
				t.Fatalf("want exit %d with %q, got exit %d:\n%s", c.code, c.want, code, out)
			}
		})
	}
}

// A check that cannot read its inputs fails as "check failed" (exit 2), never as a pass.
func TestUnreadableInputsFailAsCheckFailed(t *testing.T) {
	cases := []struct{ name, file, old, new string }{
		{"no status column", "docs/traceability.md", "| Phase (T17) | Status |", "| Phase (T17) |"},
		{"no phase table", "docs/traceability.md", "| Phase | Status |", "| Stage | Status |"},
		{"a bad phase row", "docs/traceability.md", "| 2 | open |", "| two | open |"},
		{"a story defined twice", "docs/system.md", "### S-01 · The README", "### P-01 · Again"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := runIn(t, fixture(t, c.file, c.old, c.new))
			if code != 2 || !strings.Contains(out, "check failed") {
				t.Fatalf("want exit 2 check failed, got exit %d:\n%s", code, out)
			}
		})
	}
	t.Run("a missing story file", func(t *testing.T) {
		dir := fixture(t, "docs/producer.md", "", "")
		if err := os.Remove(filepath.Join(dir, "docs", "system.md")); err != nil {
			t.Fatal(err)
		}
		if code, _ := runIn(t, dir); code != 2 {
			t.Fatalf("want exit 2, got %d", code)
		}
	})
	t.Run("a bad flag", func(t *testing.T) {
		if code := run([]string{"-nope"}, &bytes.Buffer{}); code != 2 {
			t.Fatalf("want exit 2, got %d", code)
		}
	})
}

func TestRefsInReadsOnlyWholeReferences(t *testing.T) {
	cases := map[string]int{
		"TestS21_AC1_Name":    1,
		"TestXS21_AC1":        0,
		"S21_AC12":            1,
		"S21_AC1 and C04_AC2": 2,
		"S2_AC1":              0,
	}
	for name, want := range cases {
		if got := len(refsIn(name, "x")); got != want {
			t.Errorf("refsIn(%q) = %d refs, want %d", name, got, want)
		}
	}
	if r := refsIn("S21_AC12", "x"); r[0].story != "S-21" || r[0].criterion != 12 {
		t.Errorf("refsIn(S21_AC12) = %+v", r[0])
	}
}
