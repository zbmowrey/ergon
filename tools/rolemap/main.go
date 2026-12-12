// Command rolemap keeps the import rules of docs/01-architecture.md section 4 in one place (D-29).
//
// tools/rolemap/roles.json is the map. From it this command writes the depguard block of
// .golangci.yml and the whole of .go-arch-lint.yml, and it checks that the role table in
// docs/01-architecture.md names the same roles and packages.
//
//	go run ./tools/rolemap -write   regenerate both configs
//	go run ./tools/rolemap          fail (exit 1) when a config or the doc has drifted
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

const (
	mapPath      = "tools/rolemap/roles.json"
	golangciPath = ".golangci.yml"
	archPath     = ".go-arch-lint.yml"
	docPath      = "docs/01-architecture.md"
	beginMarker  = "    # BEGIN rolemap"
	endMarker    = "    # END rolemap"
	docRef       = "docs/01-architecture.md section 4"
)

type component struct {
	Name        string   `json:"name"`
	In          []string `json:"in"`
	MayDependOn []string `json:"mayDependOn"`
	// Vendors, when set, replaces the role's vendor list for this component.
	Vendors []string `json:"vendors"`
}

func (c component) vendors(r role) []string {
	if c.Vendors != nil {
		return c.Vendors
	}
	return r.Vendors
}

type role struct {
	Role        string      `json:"role"`
	Std         bool        `json:"std"`
	StdDeny     []string    `json:"stdDeny"`
	Vendors     []string    `json:"vendors"`
	TestVendors []string    `json:"testVendors"`
	Framework   bool        `json:"framework"`
	Any         bool        `json:"any"`
	Components  []component `json:"components"`
}

type roleMap struct {
	Module    string `json:"module"`
	Framework string `json:"framework"`
	Roles     []role `json:"roles"`
	// ReflectAllow lists the file globs that may import reflect: every other file is refused
	// (09#4 D7). "$test" stands for every _test.go file.
	ReflectAllow []string `json:"reflectAllow"`
}

func main() {
	write := flag.Bool("write", false, "regenerate the configs instead of checking them")
	flag.Parse()
	if err := run(*write); err != nil {
		fmt.Fprintln(os.Stderr, "rolemap:", err)
		os.Exit(1)
	}
}

func run(write bool) error {
	m, err := load(mapPath)
	if err != nil {
		return err
	}
	golangci, err := os.ReadFile(golangciPath)
	if err != nil {
		return err
	}
	wantGolangci, err := spliceDepguard(string(golangci), depguardBlock(m))
	if err != nil {
		return err
	}
	wantArch := archConfig(m)
	if write {
		if werr := os.WriteFile(golangciPath, []byte(wantGolangci), 0o644); werr != nil { //nolint:gosec // the generated config must stay world-readable
			return werr
		}
		return os.WriteFile(archPath, []byte(wantArch), 0o644) //nolint:gosec // the generated config must stay world-readable
	}
	var problems []string
	if string(golangci) != wantGolangci {
		problems = append(problems, golangciPath+" is not what "+mapPath+" generates")
	}
	if have, readErr := os.ReadFile(archPath); readErr != nil || string(have) != wantArch {
		problems = append(problems, archPath+" is not what "+mapPath+" generates")
	}
	doc, err := os.ReadFile(docPath)
	if err != nil {
		return err
	}
	problems = append(problems, checkDoc(m, string(doc))...)
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n") + "\nrun: just rolemap-write, or bring the doc's role table in line")
	}
	fmt.Println("rolemap: configs and doc match", mapPath)
	return nil
}

// load reads and validates the role map at path.
func load(path string) (roleMap, error) {
	var m roleMap
	b, err := os.ReadFile(path) //nolint:gosec // dev tool: the path is a fixed constant or a test fixture
	if err != nil {
		return m, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if err := m.validate(path); err != nil {
		return m, err
	}
	return m, nil
}

// componentNames returns the set of component names, refusing a name used twice.
func (m roleMap) componentNames(path string) (map[string]bool, error) {
	names := map[string]bool{}
	for _, r := range m.Roles {
		for _, c := range r.Components {
			if names[c.Name] {
				return nil, fmt.Errorf("%s: component %q is defined twice", path, c.Name)
			}
			names[c.Name] = true
		}
	}
	return names, nil
}

// validate checks that component names are unique and every dependency names a component.
func (m roleMap) validate(path string) error {
	names, err := m.componentNames(path)
	if err != nil {
		return err
	}
	for _, r := range m.Roles {
		for _, c := range r.Components {
			for _, d := range c.MayDependOn {
				if !names[d] {
					return fmt.Errorf("%s: %s may depend on unknown component %q", path, c.Name, d)
				}
			}
		}
	}
	return nil
}

// dirs returns the directories of the named component.
func (m roleMap) dirs(name string) []string {
	for _, r := range m.Roles {
		for _, c := range r.Components {
			if c.Name == name {
				return c.In
			}
		}
	}
	return nil
}

func (m roleMap) importPath(dir string) string {
	if dir == "." {
		return m.Module
	}
	return m.Module + "/" + dir
}

// q quotes a YAML scalar as a JSON string, which YAML reads the same way.
func q(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err) // a string always marshals; this cannot happen
	}
	return string(b)
}

// deny is one denied import with the reason shown when depguard refuses it.
type deny struct{ pkg, desc string }

// ruleSpec is one depguard rule of the generated block.
type ruleSpec struct {
	name, mode string
	files      []string
	allow      []string
	denies     []deny
}

// writeRule writes one depguard rule in the generated block.
func writeRule(b *strings.Builder, r ruleSpec) {
	fmt.Fprintf(b, "        %s:\n          list-mode: %s\n          files:\n", r.name, r.mode)
	for _, f := range r.files {
		fmt.Fprintf(b, "            - %s\n", q(f))
	}
	if len(r.allow) > 0 {
		b.WriteString("          allow:\n")
		for _, a := range r.allow {
			fmt.Fprintf(b, "            - %s\n", q(a))
		}
	}
	if len(r.denies) > 0 {
		b.WriteString("          deny:\n")
		for _, d := range r.denies {
			fmt.Fprintf(b, "            - pkg: %s\n              desc: %s\n", q(d.pkg), q(d.desc))
		}
	}
}

// componentAllow lists every import path a component's production files may use.
func componentAllow(m roleMap, r role, c component) []string {
	allow := []string{}
	if r.Std {
		allow = append(allow, "$gostd")
	}
	allow = append(allow, c.vendors(r)...)
	if r.Framework {
		allow = append(allow, m.Framework)
	}
	for _, d := range c.In {
		allow = append(allow, m.importPath(d))
	}
	for _, dep := range c.MayDependOn {
		for _, d := range m.dirs(dep) {
			allow = append(allow, m.importPath(d))
		}
	}
	return allow
}

// componentDenies lists the imports a component is refused: the framework first (when its
// role may not use it), then the role's denied standard-library packages.
func componentDenies(m roleMap, r role, c component) []deny {
	var denies []deny
	if !r.Framework {
		denies = append(denies, deny{m.Framework, fmt.Sprintf("D1 role %s (%s) may not import the framework (%s)", r.Role, c.Name, docRef)})
	}
	for _, p := range r.StdDeny {
		what := p + " or its subpackages"
		if exact, ok := strings.CutSuffix(p, "$"); ok {
			what = exact
		}
		denies = append(denies, deny{p, fmt.Sprintf("D1 role %s (%s) may not import %s (%s)", r.Role, c.Name, what, docRef)})
	}
	return denies
}

// writeComponentRules writes the production, standard-library and test rules of one component.
func writeComponentRules(b *strings.Builder, m roleMap, r role, c component) {
	var files []string
	for _, d := range c.In {
		files = append(files, "**/"+d+"/**")
	}
	allow := componentAllow(m, r, c)
	denies := componentDenies(m, r, c)
	testRule := !r.Framework && len(c.In) > 0 && strings.HasPrefix(c.In[0], "internal/")
	prodFiles := append(slices.Clone(files), "!$test")
	if !testRule {
		prodFiles = files
	}
	// In strict mode an allowed standard-library package beats a deny entry, so the
	// standard-library denials get a lax rule of their own.
	writeRule(b, ruleSpec{c.Name, "strict", prodFiles, allow, denies[:min(1, len(denies))]})
	if len(r.StdDeny) > 0 {
		writeRule(b, ruleSpec{c.Name + "-std", "lax", prodFiles, nil, denies[1:]})
	}
	if testRule {
		var testFiles []string
		for _, d := range c.In {
			testFiles = append(testFiles, "**/"+d+"/**/*_test.go")
		}
		testAllow := append(slices.Clone(allow), r.TestVendors...)
		testAllow = append(testAllow, m.importPath("internal/harness"))
		writeRule(b, ruleSpec{c.Name + "-tests", "strict", testFiles, testAllow, denies[:1]})
	}
}

// depguardBlock is one strict rule per component for its production files, and one rule per
// component for its test files, which only keeps the framework out (01#5.3, the closure check).
func depguardBlock(m roleMap) string {
	var b strings.Builder
	b.WriteString(beginMarker + " (generated by tools/rolemap from " + mapPath + "; do not edit)\n")
	b.WriteString("    depguard:\n      rules:\n")
	for _, r := range m.Roles {
		if r.Any {
			continue
		}
		for _, c := range r.Components {
			writeComponentRules(&b, m, r, c)
		}
	}
	writeReflectRule(&b, m)
	b.WriteString(endMarker + "\n")
	return b.String()
}

// writeReflectRule writes the D7 rule: package reflect is refused in every file but the allow-list.
func writeReflectRule(b *strings.Builder, m roleMap) {
	files := []string{"**/*.go"}
	for _, f := range m.ReflectAllow {
		files = append(files, "!"+f)
	}
	writeRule(b, ruleSpec{"reflect-allow-list", "lax", files, nil, []deny{{"reflect", "D7 (09#4): package reflect only in tests and the store test kit; see reflectAllow in tools/rolemap/roles.json"}}})
}

func spliceDepguard(cfg, block string) (string, error) {
	start := strings.Index(cfg, beginMarker)
	end := strings.Index(cfg, endMarker)
	if start < 0 || end < start {
		return "", fmt.Errorf("%s: the %q and %q lines are missing", golangciPath, strings.TrimSpace(beginMarker), strings.TrimSpace(endMarker))
	}
	end += len(endMarker)
	if end < len(cfg) && cfg[end] == '\n' {
		end++
	}
	return cfg[:start] + block + cfg[end:], nil
}

// archDep is what one component may depend on in .go-arch-lint.yml.
type archDep struct {
	any    bool
	mayDep []string
	canUse []string
}

// archComponent writes one component's directories and returns what it may depend on.
// addVendor registers a vendor import path and returns its name.
func archComponent(b *strings.Builder, m roleMap, r role, c component, addVendor func(string) string) archDep {
	fmt.Fprintf(b, "  %s:\n    in:\n", c.Name)
	for _, d := range c.In {
		in := d
		if d != "." {
			in = d + "/**"
		}
		fmt.Fprintf(b, "      - %s\n", q(in))
	}
	dp := archDep{any: r.Any, mayDep: c.MayDependOn}
	for _, v := range c.vendors(r) {
		dp.canUse = append(dp.canUse, addVendor(v))
	}
	if r.Framework {
		dp.canUse = append(dp.canUse, addVendor(m.Framework))
	}
	return dp
}

// archComponents writes the components section and returns the component order, each
// component's dependencies and the vendors they use (name to import path).
func archComponents(b *strings.Builder, m roleMap) ([]string, map[string]archDep, map[string]string) {
	vendors := map[string]string{}
	addVendor := func(p string) string {
		name := strings.NewReplacer("/", "-", ".", "-").Replace(p)
		vendors[name] = p
		return name
	}
	deps := map[string]archDep{}
	var order []string
	b.WriteString("components:\n")
	for _, r := range m.Roles {
		for _, c := range r.Components {
			order = append(order, c.Name)
			deps[c.Name] = archComponent(b, m, r, c, addVendor)
		}
	}
	return order, deps, vendors
}

// writeArchVendors writes the vendors section in name order.
func writeArchVendors(b *strings.Builder, vendors map[string]string) {
	names := make([]string, 0, len(vendors))
	for n := range vendors {
		names = append(names, n)
	}
	slices.Sort(names)
	b.WriteString("vendors:\n")
	for _, n := range names {
		fmt.Fprintf(b, "  %s:\n    in:\n      - %s\n      - %s\n", n, q(vendors[n]), q(vendors[n]+"/**"))
	}
}

// writeArchDeps writes the deps section in component order.
func writeArchDeps(b *strings.Builder, order []string, deps map[string]archDep) {
	b.WriteString("deps:\n")
	for _, n := range order {
		d := deps[n]
		fmt.Fprintf(b, "  %s:\n", n)
		if d.any {
			b.WriteString("    anyProjectDeps: true\n    anyVendorDeps: true\n")
			continue
		}
		b.WriteString("    mayDependOn:\n")
		fmt.Fprintf(b, "      - %s\n", n)
		for _, x := range d.mayDep {
			fmt.Fprintf(b, "      - %s\n", x)
		}
		if len(d.canUse) > 0 {
			b.WriteString("    canUse:\n")
			for _, x := range d.canUse {
				fmt.Fprintf(b, "      - %s\n", x)
			}
		}
	}
}

// archConfig renders the whole of .go-arch-lint.yml from the role map.
func archConfig(m roleMap) string {
	var b strings.Builder
	b.WriteString("# Generated by tools/rolemap from " + mapPath + "; do not edit. Run: just rolemap-write\n")
	b.WriteString("version: 3\nworkdir: .\nallow:\n  depOnAnyVendor: false\n")
	b.WriteString("excludeFiles:\n  - " + q("^.*_test\\.go$") + "\n")
	b.WriteString("exclude:\n  - node_modules\n")
	order, deps, vendors := archComponents(&b, m)
	writeArchVendors(&b, vendors)
	writeArchDeps(&b, order, deps)
	return b.String()
}

var (
	rowRe  = regexp.MustCompile(`^\| \*\*([a-z]+)\*\* \| ([^|]*) \|`)
	pathRe = regexp.MustCompile("`([^`]+)`")
)

// docRoleTable reads the role table of the doc into role name to package paths.
func docRoleTable(doc string) map[string][]string {
	docRoles := map[string][]string{}
	for line := range strings.SplitSeq(doc, "\n") {
		if strings.HasPrefix(line, "## ") {
			break
		}
		g := rowRe.FindStringSubmatch(line)
		if g == nil {
			continue
		}
		for _, p := range pathRe.FindAllStringSubmatch(g[2], -1) {
			path := strings.TrimSuffix(p[1], "/")
			if path == "main.go" {
				path = "."
			}
			docRoles[g[1]] = append(docRoles[g[1]], path)
		}
	}
	return docRoles
}

// checkRole compares one role's directories with the paths the doc names for it.
func checkRole(r role, paths []string) []string {
	var problems []string
	var dirs []string
	for _, c := range r.Components {
		dirs = append(dirs, c.In...)
	}
	for _, d := range dirs {
		if !slices.ContainsFunc(paths, func(p string) bool { return covers(p, d) }) {
			problems = append(problems, fmt.Sprintf("%s: role %s: %s is in the map but not in the doc", docPath, r.Role, d))
		}
	}
	for _, p := range paths {
		if !slices.ContainsFunc(dirs, func(d string) bool { return covers(p, d) }) {
			problems = append(problems, fmt.Sprintf("%s: role %s: %s is in the doc but not in the map", docPath, r.Role, p))
		}
	}
	return problems
}

// checkDoc compares the role table of 01#4 with the map: the same roles, and every package
// path the doc names for a role is one of the map's directories for that role, or covers them
// ("internal/core/..."), and the other way round.
func checkDoc(m roleMap, doc string) []string {
	start := strings.Index(doc, "**The role map.**")
	if start < 0 {
		return []string{docPath + ": the role map table was not found"}
	}
	docRoles := docRoleTable(doc[start:])
	var problems []string
	for _, r := range m.Roles {
		paths, ok := docRoles[r.Role]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: role %s is in the map but not in the doc's table", docPath, r.Role))
			continue
		}
		delete(docRoles, r.Role)
		problems = append(problems, checkRole(r, paths)...)
	}
	for r := range docRoles {
		problems = append(problems, fmt.Sprintf("%s: role %s is in the doc's table but not in the map", docPath, r))
	}
	slices.Sort(problems)
	return problems
}

// covers reports whether a path named in the doc ("x/..." covers x and below) names dir.
func covers(docPath, dir string) bool {
	if base, ok := strings.CutSuffix(docPath, "/..."); ok {
		return dir == base || strings.HasPrefix(dir, base+"/")
	}
	return docPath == dir
}
