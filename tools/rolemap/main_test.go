package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func testMap() roleMap {
	return roleMap{
		Module:    "example.com/m",
		Framework: "go.laravel.com",
		Roles: []role{
			{Role: "core", Std: true, StdDeny: []string{"os", "net$"}, Components: []component{
				{Name: "core-domain", In: []string{"internal/core/domain"}},
			}},
			{Role: "shell", Std: true, Framework: true, Components: []component{
				{Name: "shell", In: []string{"routes"}, MayDependOn: []string{"core-domain"}},
			}},
		},
	}
}

func TestTheRepositoryMatchesItsMap(t *testing.T) {
	t.Chdir("../..")
	if err := run(false); err != nil {
		t.Fatal(err)
	}
}

func TestTheCoreRuleDeniesTheFrameworkByName(t *testing.T) {
	block := depguardBlock(testMap())
	for _, want := range []string{
		"core-domain:\n          list-mode: strict",
		`pkg: "go.laravel.com"`,
		"D1 role core (core-domain) may not import the framework",
		"core-domain-std:\n          list-mode: lax",
		"may not import net (",
		"may not import os or its subpackages",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("depguard block lacks %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "shell-std") || strings.Contains(block, "shell-tests") {
		t.Errorf("the shell may import the framework and has no extra rules:\n%s", block)
	}
}

func TestADocThatDisagreesWithTheMapIsReported(t *testing.T) {
	doc := "**The role map.**\n\n| Role | Packages |\n|---|---|\n" +
		"| **core** | `internal/core/...` | x |\n" +
		"| **shell** | `routes`, `handlers` | x |\n" +
		"| **extra** | `extra` | x |\n\n## 5. Next\n| **ignored** | `after` | x |\n"
	got := strings.Join(checkDoc(testMap(), doc), "\n")
	for _, want := range []string{
		"role shell: handlers is in the doc but not in the map",
		"role extra is in the doc's table but not in the map",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("checkDoc lacks %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "ignored") || strings.Contains(got, "role core") {
		t.Errorf("unexpected problem in:\n%s", got)
	}
}

func TestSplicingNeedsBothMarkers(t *testing.T) {
	if _, err := spliceDepguard("linters:\n", "x"); err == nil {
		t.Fatal("want an error when the markers are missing")
	}
	got, err := spliceDepguard("a\n"+beginMarker+" old\nold\n"+endMarker+"\nb\n", "NEW\n")
	if err != nil || got != "a\nNEW\nb\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// S-29 criterion 1: for every component of the core, the generated depguard rules deny the
// framework and each standard package the role may not use (HTTP, SQL, the environment), each
// with a message that names the import and the rule, and .golangci.yml carries those rules.
func TestS29_AC1_ACoreImportOutsideItsRoleIsRefusedByName(t *testing.T) {
	t.Chdir("../..")
	m, err := load(mapPath)
	if err != nil {
		t.Fatal(err)
	}
	block := depguardBlock(m)
	cfg, err := os.ReadFile(golangciPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), block) {
		t.Errorf("%s does not carry the depguard rules of %s", golangciPath, mapPath)
	}
	checked := 0
	for _, r := range m.Roles {
		if r.Role != "core" {
			continue
		}
		for _, std := range []string{"net/http", "database/sql", "os"} {
			if !slices.Contains(r.StdDeny, std) {
				t.Errorf("the core role does not deny %s", std)
			}
		}
		for _, c := range r.Components {
			checked++
			checkCoreRules(t, m, r, c, block)
		}
	}
	if checked == 0 {
		t.Fatalf("%s has no core component", mapPath)
	}
}

// checkCoreRules fails t for each rule text the generated block lacks for one core component.
func checkCoreRules(t *testing.T, m roleMap, r role, c component, block string) {
	t.Helper()
	rule := "D1 role core (" + c.Name + ") may not import "
	wants := []string{
		c.Name + ":\n          list-mode: strict",
		"- pkg: " + q(m.Framework) + "\n              desc: \"" + rule + "the framework (" + docRef + ")\"",
	}
	for _, std := range r.StdDeny {
		wants = append(wants, "- pkg: "+q(std)+"\n              desc: \""+rule+strings.TrimSuffix(std, "$"))
	}
	for _, want := range wants {
		if !strings.Contains(block, want) {
			t.Errorf("the depguard rules lack %q", want)
		}
	}
}

// S-29 criterion 2 asks for the upgrade drill (01#13 B8), which waits for the first framework
// release after the pinned one (PH-09). Until it runs, this test stands in (decision PW-3b): no
// package of the plain-Go side, its tests included, has the framework anywhere in its import
// closure, so a framework bump has no file there to change.
func TestS29_AC2_NoPackageOfThePlainSideReachesTheFramework(t *testing.T) {
	t.Chdir("../..")
	m, err := load(mapPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "list", "-test", "-f", `{{.ImportPath}} {{join .Deps " "}}`, "./internal/...")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	listed := 0
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		pkg, deps, _ := strings.Cut(line, " ")
		listed++
		for dep := range strings.FieldsSeq(deps) {
			if dep == m.Framework || strings.HasPrefix(dep, m.Framework+"/") {
				t.Errorf("%s reaches the framework through %s", pkg, dep)
				break
			}
		}
	}
	if listed < 2 {
		t.Fatalf("go list named %d package(s) under internal/", listed)
	}
}
