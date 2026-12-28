package rest_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestS07_AC1_EveryRefusalCodeIsInTheCatalogueAndBothMappings walks the core's source (W2-15's
// done-when): every refusal code it can return is a named refusal of 02#16.4 (domain.Codes), has an
// HTTP status and a problem title on REST and a retryable row on MCP; so does every named refusal.
// A RefusalError built with a code the walk cannot read as one of the named constants fails it.
func TestS07_AC1_EveryRefusalCodeIsInTheCatalogueAndBothMappings(t *testing.T) {
	consts := refusalConstants(t, filepath.Join("..", "core", "domain", "refusal.go"))
	used := map[domain.Code]bool{}
	for _, dir := range []string{filepath.Join("..", "core", "domain"), filepath.Join("..", "core", "ops")} {
		walkCodes(t, dir, consts, used)
	}
	if len(used) < 6 {
		t.Fatalf("the walk found %d codes in the core; it does not see the refusals", len(used))
	}
	all := slices.Clone(domain.Codes())
	for c := range used {
		if !slices.Contains(domain.Codes(), c) {
			t.Errorf("the core returns %s, which is not a named refusal of 02#16.4", c)
		}
		all = append(all, c)
	}
	for _, c := range all {
		if _, ok := rest.StatusOf(c); !ok {
			t.Errorf("%s has no HTTP status (04#10)", c)
		}
		if _, ok := transport.Title(string(c)); !ok {
			t.Errorf("%s has no problem title (04#10)", c)
		}
		if _, ok := mcp.Retryable(c); !ok {
			t.Errorf("%s has no row in MCP's table (05#13)", c)
		}
	}
}

// S-07 criterion 1 on REST: every named refusal is answered as a problem document with that code,
// its status, its title and the members its code carries.
func TestS07_AC1_EveryRefusalIsAProblemWithItsCode(t *testing.T) {
	for _, c := range domain.Codes() {
		ref := &domain.RefusalError{
			Code: c, Detail: "d", Capability: domain.CapAdmin, Entity: domain.EntityTask, Version: 4,
			Status: domain.StatusReady, Allowed: []string{"task.unready"}, Missing: []string{"lane"}, Limit: "title", Max: 200,
			Cycle: []string{"ERG-1", "ERG-2", "ERG-1"}, Existing: "0193b6a0-0000-7000-8000-000000000001",
		}
		rec := httptest.NewRecorder()
		rest.Fail(rec, httptest.NewRequest(http.MethodGet, "/api/v1/x", nil), ref)
		p := decode(t, replyOf(t, rec))
		want, _ := rest.StatusOf(c)
		if rec.Code != want || p["code"] != string(c) || p["type"] != "urn:ergon:problem:"+string(c) || p["title"] == "" {
			t.Errorf("%s: %d %v", c, rec.Code, p)
		}
		members := map[domain.Code]string{
			domain.CodeForbidden: "capability", domain.CodeNotFound: "entity", domain.CodeVersionConflict: "current_version",
			domain.CodeInvalidTransition: "allowed_operations", domain.CodeNotReady: "missing", domain.CodeLimitExceeded: "max",
			domain.CodeCycle: "cycle", domain.CodeDuplicate: "existing",
		}
		if m, ok := members[c]; ok && p[m] == nil {
			t.Errorf("%s: no member %s in %v", c, m, p)
		}
	}
	rec := httptest.NewRecorder()
	rest.Fail(rec, httptest.NewRequest(http.MethodGet, "/api/v1/x", nil), &domain.RefusalError{Code: "made_up", Detail: "secret"})
	if p := decode(t, replyOf(t, rec)); rec.Code != 500 || p["code"] != "internal" || strings.Contains(fmt.Sprint(p), "secret") {
		t.Errorf("an unmapped code: %d %v", rec.Code, p)
	}
}

// refusalConstants reads the const block of refusal.go: each Code constant's name and value.
func refusalConstants(t *testing.T, path string) map[string]domain.Code {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]domain.Code{}
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Values) != 1 {
			return true
		}
		if typ, _ := spec.Type.(*ast.Ident); typ != nil && typ.Name == "Code" {
			lit, _ := spec.Values[0].(*ast.BasicLit)
			if v, err := strconv.Unquote(lit.Value); err == nil {
				out[spec.Names[0].Name] = domain.Code(v)
			}
		}
		return true
	})
	return out
}

// walkCodes adds to used every Code constant the non-test files of dir name, and fails a
// RefusalError literal whose Code is not one of them.
func walkCodes(t *testing.T, dir string, consts map[string]domain.Code, used map[domain.Code]bool) {
	t.Helper()
	for _, path := range sourceFiles(t, dir) {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && constName(lit.Type) == "RefusalError" && !namedCode(lit, consts) {
				t.Errorf("%s: a refusal's Code is not a named constant", path)
			}
			if c, ok := consts[constName(n)]; ok {
				used[c] = true
			}
			return true
		})
	}
}

// sourceFiles are the Go files of dir but its tests and refusal.go, which only declares the codes.
func sourceFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && name != "refusal.go" {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out
}

// namedCode reports whether a RefusalError literal's Code, if it sets one, is a named constant.
func namedCode(lit *ast.CompositeLit, consts map[string]domain.Code) bool {
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, _ := kv.Key.(*ast.Ident); key != nil && key.Name == "Code" && consts[constName(kv.Value)] == "" {
			return false
		}
	}
	return true
}

// constName is the name n refers to, as an identifier or as domain.<name>.
func constName(n ast.Node) string {
	switch x := n.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if pkg, _ := x.X.(*ast.Ident); pkg != nil && pkg.Name == "domain" {
			return x.Sel.Name
		}
	}
	return ""
}

func TestStaleDecisionWithholdsCurrentVersion(t *testing.T) {
	rec := httptest.NewRecorder()
	rest.Fail(rec, httptest.NewRequest(http.MethodPost, "/api/v1/x", nil), &domain.RefusalError{Code: domain.CodeVersionConflict})
	p := decode(t, replyOf(t, rec))
	if _, present := p["current_version"]; present || rec.Code != http.StatusConflict || p["code"] != "version_conflict" {
		t.Errorf("stale decision: %d %v", rec.Code, p)
	}
}
