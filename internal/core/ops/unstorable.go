package ops

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// checkStorable refuses a write whose input carries text no store can hold, wherever in the input
// it lies, so that a member added later is covered too (ERG-1770). The input is read as its JSON,
// which leaves out file bytes. It runs after the operation's own validation, whose words come
// first.
func checkStorable(in any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	if !domain.UnstorableJSON(b) {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the input holds text that cannot be stored", Fields: []domain.FieldProblem{{
		Field: unstorableMember(b), Code: domain.FieldMalformed, Problem: "must hold no NUL character or half of a surrogate pair",
	}}}
}

// unstorableMember names the input's member that holds the text, "" when the input has none.
func unstorableMember(b []byte) string {
	var members map[string]json.RawMessage
	if json.Unmarshal(b, &members) != nil {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(members)) {
		if domain.UnstorableJSON(members[name]) {
			return name
		}
	}
	return ""
}
