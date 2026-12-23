package domain

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// CustomKeysMax is the most keys a task's custom object may hold (02#18, P-22 criterion 2).
const CustomKeysMax = 50

// checkCustom is P-22 criteria 2 and 3 on a custom object already read: at most CustomKeysMax keys,
// and no key that is the name of a task field, compared without case (decision W2-40a). Only the
// top-level keys are judged; what lies under them is the caller's.
func checkCustom(written json.RawMessage, object map[string]json.RawMessage) issue {
	if UnstorableJSON(written) { // it is kept as written, so judged as written
		return bad(FieldMalformed, "must hold no NUL character or half of a surrogate pair, and be UTF-8")
	}
	if i := checkNumbers(written); i.text != "" {
		return i
	}
	if n := len(object); n > CustomKeysMax {
		return issue{code: FieldTooLong, text: fmt.Sprintf("has %d keys; at most %d are allowed", n, CustomKeysMax), max: CustomKeysMax}
	}
	for _, k := range slices.Sorted(maps.Keys(object)) {
		if f, ok := FieldNamed(strings.ToLower(k)); ok {
			return bad(FieldNotAllowed, fmt.Sprintf("key %q is the name of the task field %s: set that field itself, or use another key", k, f.Name))
		}
	}
	return issue{}
}

// checkNumbers judges the numbers of a valid JSON text of at most CustomMax bytes as PostgreSQL
// gives them back, written out without an exponent: each one it can hold, and the whole text still
// within CustomMax, or a few KB of 1e131071 would read back as hundreds of MB (ERG-1794).
func checkNumbers(written json.RawMessage) issue {
	size, ok := sizeWrittenOut(written)
	switch {
	case !ok:
		return bad(FieldOutOfRange, fmt.Sprintf("holds a number that cannot be stored: at most %d digits before the decimal point and %d after it", numberWholeMax, numberFractionMax))
	case size > CustomMax:
		return tooLong(CustomMax, "is larger than %d bytes with its numbers written out in full, as they are read back")
	}
	return issue{}
}
