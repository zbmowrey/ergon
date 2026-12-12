package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const plantedHost = "planted-host.example-private.test"

func setup(t *testing.T, list string, files map[string]string) (listPath, dir string) {
	t.Helper()
	base := t.TempDir()
	listPath = filepath.Join(base, "list")
	if err := os.WriteFile(listPath, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(base, "tree")
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return listPath, dir
}

func scan(args []string, env string) (code int, out, errOut string) {
	var stdout, stderr bytes.Buffer
	code = run(args, env, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// S21_AC1, S21_AC3: a planted private hostname fails and names file and line only.
func TestS21_AC1_PlantedHostnameNamesFileAndLineOnly(t *testing.T) {
	list, dir := setup(t, "# comment\n"+plantedHost+"\n", map[string]string{
		"docs/a.md": "line one\nsee " + strings.ToUpper(plantedHost) + " here\n",
		"docs/b.md": "nothing\n",
	})
	code, out, errOut := scan([]string{"-list", list, dir}, "")
	if code != exitFindings {
		t.Fatalf("exit %d, want %d", code, exitFindings)
	}
	want := filepath.Join(dir, "docs/a.md") + ":2: private string\n"
	if out != want {
		t.Fatalf("out %q, want %q", out, want)
	}
	if strings.Contains(strings.ToLower(out+errOut), plantedHost) {
		t.Fatal("output reveals the private value")
	}
}

// S21_AC2: the list is read at run time from outside the tree, via the environment.
func TestS21_AC2_ListFromEnvironment(t *testing.T) {
	list, dir := setup(t, "re:\\b10\\.9\\.8\\.[0-9]+\\b\n", map[string]string{"x.txt": "host 10.9.8.7\n"})
	code, out, _ := scan([]string{dir}, list)
	if code != exitFindings || !strings.HasSuffix(out, "x.txt:1: private string\n") {
		t.Fatalf("exit %d out %q", code, out)
	}
}

func TestCleanTreePasses(t *testing.T) {
	list, dir := setup(t, plantedHost+"\n", map[string]string{"a.md": "public text\n", ".git/config": plantedHost})
	if code, out, _ := scan([]string{"-list", list, dir}, ""); code != exitClean || out != "" {
		t.Fatalf("exit %d out %q", code, out)
	}
}

func TestUnreadableOrEmptyListFails(t *testing.T) {
	_, dir := setup(t, "", map[string]string{"a.md": "x\n"})
	for name, args := range map[string][]string{
		"none":    {dir},
		"missing": {"-list", filepath.Join(dir, "absent"), dir},
	} {
		if code, _, _ := scan(args, ""); code != exitError {
			t.Errorf("%s: exit %d, want %d", name, code, exitError)
		}
	}
	empty, dir2 := setup(t, "# only a comment\n\n", map[string]string{"a.md": "x\n"})
	if code, _, _ := scan([]string{"-list", empty, dir2}, ""); code != exitError {
		t.Errorf("empty list: exit %d", code)
	}
}

func TestBadRegexNamesLineNotValue(t *testing.T) {
	list, dir := setup(t, "ok\nre:secret-(\n", map[string]string{"a.md": "x\n"})
	code, _, errOut := scan([]string{"-list", list, dir}, "")
	if code != exitError || !strings.Contains(errOut, "line 2") || strings.Contains(errOut, "secret") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
}

// PS-b: an allowed form (a GitHub noreply address) is taken out before the list is matched, so
// a list entry inside it does not count, while the same entry elsewhere on the line still does.
func TestExceptionsAllowTakesTextOutBeforeMatching(t *testing.T) {
	const noreply = "Co-authored-by: someone <123+planted-login@users.noreply.github.com>"
	list, dir := setup(t, "planted-login@\n", map[string]string{
		"msg/clean":  noreply + "\n",
		"msg/leak":   noreply + " and planted-login@home.example.test\n",
		"exceptions": "# public\nallow [0-9]+\\+[a-z0-9-]+@users\\.noreply\\.github\\.com\nhistory-through 0123abc\n",
	})
	exc := filepath.Join(dir, "exceptions")
	msg := filepath.Join(dir, "msg")
	if code, out, _ := scan([]string{"-list", list, msg}, ""); code != exitFindings || strings.Count(out, "private string") != 2 {
		t.Fatalf("without exceptions: exit %d out %q", code, out)
	}
	code, out, errOut := scan([]string{"-list", list, "-exceptions", exc, msg}, "")
	if code != exitFindings || out != filepath.Join(msg, "leak")+":1: private string\n" {
		t.Fatalf("with exceptions: exit %d out %q", code, out)
	}
	if strings.Contains(out+errOut, "planted-login") {
		t.Fatal("output reveals the private value")
	}
}

// PS-g: the name next to a noreply address is allowed in an identity line or a trailer, whatever
// the order of the allow lines; the same name in message text or next to another address is not.
func TestExceptionsAllowNameNextToNoreplyInIdentityAndTrailers(t *testing.T) {
	const (
		name     = "Planted Person"
		noreply  = "<123+planted-login@users.noreply.github.com>"
		address  = `[0-9]+\+[a-z0-9-]+@users\.noreply\.github\.com`
		nameRule = `^\s*(author|committer|co-authored-by:|signed-off-by:)\s+[^<>@]*<` + address + `>\s*$`
	)
	list, dir := setup(t, "planted person\nplanted-login@\n", map[string]string{
		"ok/identity":   "author " + name + " " + noreply + "\ncommitter GitHub <noreply@github.com>\n",
		"ok/trailers":   "fix: x\n\nCo-authored-by: " + name + " " + noreply + "\nSigned-off-by: " + name + " " + noreply + "\n",
		"bad/text":      "thanks to " + name + "\n",
		"bad/other":     "author " + name + " <someone@example.test>\n",
		"bad/prefix":    "see " + name + " " + noreply + "\n",
		"bad/two":       "Co-authored-by: " + name + " " + noreply + " and " + name + "\n",
		"name-first":    "allow " + nameRule + "\nallow " + address + "\n",
		"address-first": "allow " + address + "\nallow " + nameRule + "\n",
	})
	for _, order := range []string{"name-first", "address-first"} {
		exc := filepath.Join(dir, order)
		if code, out, _ := scan([]string{"-list", list, "-exceptions", exc, filepath.Join(dir, "ok")}, ""); code != exitClean {
			t.Errorf("%s: allowed lines: exit %d out %q", order, code, out)
		}
		code, out, errOut := scan([]string{"-list", list, "-exceptions", exc, filepath.Join(dir, "bad")}, "")
		if code != exitFindings || strings.Count(out, "private string") != 4 {
			t.Errorf("%s: name elsewhere: exit %d out %q", order, code, out)
		}
		if strings.Contains(strings.ToLower(out+errOut), "planted") {
			t.Fatal("output reveals the private value")
		}
	}
}

// PS-g: the committed exceptions file allows the name next to a noreply address in a squash
// merge's author line and trailers, and nothing else of the name.
func TestCommittedExceptionsAllowSquashIdentity(t *testing.T) {
	list, dir := setup(t, "planted person\n", map[string]string{
		"ok/identity": "author Planted Person <9+login@users.noreply.github.com>\n",
		"ok/trailer":  "Co-authored-by: Planted Person <9+login@users.noreply.github.com>\n",
		"bad/text":    "by Planted Person\n",
	})
	exc := "exceptions.txt"
	if code, out, _ := scan([]string{"-list", list, "-exceptions", exc, filepath.Join(dir, "ok")}, ""); code != exitClean {
		t.Fatalf("allowed lines: exit %d out %q", code, out)
	}
	if code, out, _ := scan([]string{"-list", list, "-exceptions", exc, filepath.Join(dir, "bad")}, ""); code != exitFindings {
		t.Fatalf("name in text: exit %d out %q", code, out)
	}
}

func TestExceptionsFileThatCannotBeReadFails(t *testing.T) {
	list, dir := setup(t, "planted\n", map[string]string{
		"a.md":    "x\n",
		"unknown": "deny something\n",
		"badre":   "allow (\n",
		"novalue": "allow\n",
	})
	for name, exc := range map[string]string{
		"missing": filepath.Join(dir, "absent"),
		"unknown": filepath.Join(dir, "unknown"),
		"badre":   filepath.Join(dir, "badre"),
		"novalue": filepath.Join(dir, "novalue"),
	} {
		code, _, errOut := scan([]string{"-list", list, "-exceptions", exc, filepath.Join(dir, "a.md")}, "")
		if code != exitError || !strings.Contains(errOut, "exceptions") {
			t.Errorf("%s: exit %d err %q", name, code, errOut)
		}
	}
}
