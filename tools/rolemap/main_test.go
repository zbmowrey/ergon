package main

import (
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
