package ops

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// checkStorable refuses a write whose input carries a NUL character, wherever in the input it
// lies, so that a member added later is covered too (ERG-1770). The input is read as its JSON,
// which leaves out file bytes. Bytes that are not UTF-8 never get this far: each adapter refuses
// them or decodes them away. It runs after the operation's own validation, whose words come first.
func checkStorable(in any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	var decoded any
	if err := json.Unmarshal(b, &decoded); err != nil {
		return err
	}
	field, bad := unstorableIn(decoded)
	if !bad {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the input holds text that cannot be stored", Fields: []domain.FieldProblem{{
		Field: field, Code: domain.FieldMalformed, Problem: "must hold no NUL character",
	}}}
}

// unstorableIn looks for unstorable text in a decoded JSON value and gives the path to it, its
// member names and indexes joined by "/". A member whose own name is unstorable is not named.
func unstorableIn(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return "", domain.Unstorable(x)
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(x)) {
			if domain.Unstorable(name) {
				return "", true
			}
			if rest, bad := unstorableIn(x[name]); bad {
				return joined(name, rest), true
			}
		}
	case []any:
		for i, item := range x {
			if rest, bad := unstorableIn(item); bad {
				return joined(strconv.Itoa(i), rest), true
			}
		}
	}
	return "", false
}

func joined(name, rest string) string {
	if rest == "" {
		return name
	}
	return name + "/" + rest
}
