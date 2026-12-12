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
