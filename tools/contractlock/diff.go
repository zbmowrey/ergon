package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// node is a decoded YAML or JSON document, or any part of one.
type node = map[string]any

// mcpBreaks is every break of the MCP contract from base to head, two tools/list goldens of one
// tool a line (05#16): a tool gone, and the breaks schema finds in its input and output.
func mcpBreaks(base, head []byte) ([]string, error) {
	b, err := tools(base)
	if err != nil {
		return nil, fmt.Errorf("the base tools/list golden: %w", err)
	}
	h, err := tools(head)
	if err != nil {
		return nil, fmt.Errorf("the tree's tools/list golden: %w", err)
	}
	c := &cmp{}
	for _, name := range slices.Sorted(maps.Keys(b)) {
		at := "tool " + name
		if _, ok := h[name]; !ok {
			c.add(at, "the tool is gone")
			continue
		}
		c.base, c.head = b[name], h[name]
		c.schema(at+" input", b[name]["inputSchema"], h[name]["inputSchema"], true, 0)
		c.schema(at+" output", b[name]["outputSchema"], h[name]["outputSchema"], false, 0)
	}
	return c.found, nil
}

func tools(golden []byte) (map[string]node, error) {
	out := map[string]node{}
	for line := range bytes.Lines(golden) {
		var t node
		if err := json.Unmarshal(line, &t); err != nil {
			return nil, err
		}
		out[fmt.Sprint(t["name"])] = t
	}
	return out, nil
}

// cmp compares a base document with a head one and keeps the breaks it finds.
type cmp struct {
	base, head node
	found      []string
}

func (c *cmp) add(at, what string, args ...any) {
	c.found = append(c.found, at+": "+fmt.Sprintf(what, args...))
}

// schema compares the schema of an argument (in) or of an answer and, through its properties and
// items, the schemas inside it. An argument may only widen: no type, enum value or argument
// dropped, no limit tightened, nothing newly required. An answer may only narrow: no field
// dropped or made optional, no new type (such as null); new fields and enum values are not
// breaks, since a client ignores what it does not know (S-09 criterion 4).
func (c *cmp) schema(at string, bv, hv any, in bool, depth int) {
	b, h := c.ref(c.base, bv), c.ref(c.head, hv)
	if b == nil || h == nil || depth > 32 {
		return
	}
	bt, ht := types(b), types(h)
	switch {
	case in && !covers(ht, bt):
		c.add(at, "takes %v, no longer %v", ht, bt)
	case !in && !covers(bt, ht):
		c.add(at, "may now be %v, not only %v", ht, bt)
	}
	if in {
		c.narrowed(at, b, h)
	}
	c.properties(at, b, h, in, depth)
	c.schema(at+"[]", b["items"], h["items"], in, depth+1)
}

// properties compares an object's members and each member's schema.
func (c *cmp) properties(at string, b, h node, in bool, depth int) {
	bprops, hprops := obj(b["properties"]), obj(h["properties"])
	breq, hreq := set(b["required"]), set(h["required"])
	for _, name := range slices.Sorted(maps.Keys(bprops)) {
		hp, ok := hprops[name]
		switch {
		case !ok && in:
			c.add(at, "the argument %s is gone", name)
		case !ok:
			c.add(at, "the field %s is gone", name)
		case !in && breq[name] && !hreq[name]:
			c.add(at, "the field %s may now be absent", name)
		}
		if ok {
			c.schema(at+"."+name, bprops[name], hp, in, depth+1)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(hreq)) {
		if in && !breq[name] {
			c.add(at, "the argument %s is now required", name)
		}
	}
}

// narrowed finds an argument's enum or limits narrowed.
func (c *cmp) narrowed(at string, b, h node) {
	if he := list(h["enum"]); he != nil {
		for _, v := range list(b["enum"]) {
			if !slices.ContainsFunc(he, func(x any) bool { return fmt.Sprint(x) == fmt.Sprint(v) }) {
				c.add(at, "no longer takes %v", v)
			}
		}
	}
	for _, k := range []string{"maxLength", "maximum", "maxItems", "maxProperties", "minLength", "minimum", "minItems", "minProperties"} {
		now, ok := num(h[k])
		old, had := num(b[k])
		upper := strings.HasPrefix(k, "max")
		if ok && (!had || upper && now < old || !upper && now > old) {
			c.add(at, "%s %s to %v", k, map[bool]string{true: "lowered", false: "raised"}[upper], now)
		}
	}
}

// num is a limit's value: YAML decodes it as an int, JSON as a float64.
func num(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// ref follows local $refs (#/components/... or #/$defs/...) in root.
func (c *cmp) ref(root node, v any) node {
	n, _ := v.(node)
	for range 16 {
		r, ok := n["$ref"].(string)
		if !ok {
			return n
		}
		n = root
		for part := range strings.SplitSeq(strings.TrimPrefix(r, "#/"), "/") {
			n = obj(n[part])
		}
	}
	return n
}

// types is a schema's types; nil when it states none (anything).
func types(n node) []string {
	if t, ok := n["type"].(string); ok {
		return []string{t}
	}
	var out []string
	for _, x := range list(n["type"]) {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

// covers is whether the types wide take every value of narrow; nil is any type.
func covers(wide, narrow []string) bool {
	if wide == nil {
		return true
	}
	for _, t := range narrow {
		if !slices.Contains(wide, t) && (t != "integer" || !slices.Contains(wide, "number")) {
			return false
		}
	}
	return narrow != nil
}

func obj(v any) node {
	n, _ := v.(node)
	return n
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func set(v any) map[string]bool {
	out := map[string]bool{}
	for _, x := range list(v) {
		out[fmt.Sprint(x)] = true
	}
	return out
}
