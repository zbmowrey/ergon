package contract

import (
	"slices"
	"strconv"
)

// Undeclared lists the members of v, a decoded JSON document, that s does not name, by path, at
// every depth where s lists the properties. The published schemas stay open (a client ignores
// what it does not know, 04#12); TS-5 holds Ergon's own answers to them closed.
func Undeclared(s *Schema, v any) []string {
	var out []string
	undeclared(s, v, "", &out)
	return out
}

func undeclared(s *Schema, v any, at string, out *[]string) {
	if s == nil {
		return
	}
	switch x := v.(type) {
	case map[string]any:
		for name, member := range x {
			p, ok := s.Properties[name]
			switch {
			case ok:
				undeclared(p, member, at+"/"+name, out)
			case s.AdditionalProperties != nil:
				undeclared(s.AdditionalProperties, member, at+"/"+name, out)
			case s.Properties != nil:
				*out = append(*out, at+"/"+name)
			}
		}
	case []any:
		for i, item := range x {
			undeclared(s.Items, item, at+"/"+strconv.Itoa(i), out)
		}
	}
	slices.Sort(*out)
}
