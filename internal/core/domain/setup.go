package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The instance's set-up (docs/02-domain-model.md sections 3 and 6): actors, lanes and tags. This
// file holds what the three share: the slug rule of handles and keys, and their changes.

// SlugMax is the longest handle or lane key.
const SlugMax = 50

// Field names the set-up rows share, and a problem every text check names.
const (
	fieldKey         = "key"
	fieldName        = "name"
	fieldDescription = "description"
	fieldColor       = "color"
	notUTF8          = "is not valid UTF-8"
	hasNUL           = "must not hold a NUL character" // PostgreSQL's text cannot store one
)

// slugRule says SlugValid's rule in a field problem.
const slugRule = "must be lower-case letters, digits and hyphens, starting with a letter or digit, at most 50 characters"

// SlugValid is the rule for an actor's handle and a lane's key (02#3, 02#6): lower-case letters,
// digits and hyphens, starting with a letter or a digit, at most 50 characters. Unlike a tag it is
// not folded: an upper-case letter is refused, since the slug is never changed once saved.
func SlugValid(s string) bool {
	if s == "" || len(s) > SlugMax {
		return false
	}
	for i, r := range s {
		alnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if !alnum && (i == 0 || r != '-') {
			return false
		}
	}
	return true
}

// lineProblem checks a one-line text of at most limit characters; nil is null, which it allows.
func lineProblem(s *string, limit int) issue {
	switch {
	case s == nil:
		return issue{}
	case !utf8.ValidString(*s):
		return bad(FieldMalformed, notUTF8)
	case strings.ContainsRune(*s, 0):
		return bad(FieldMalformed, hasNUL)
	case strings.TrimSpace(*s) == "":
		return bad(FieldMalformed, "is empty; send null for no value")
	case strings.ContainsAny(*s, "\r\n"):
		return bad(FieldMalformed, "must be one line")
	case utf8.RuneCountInString(*s) > limit:
		return tooLong(int64(limit), "is longer than %d characters")
	}
	return issue{}
}

// issue is what is wrong with one value: its field code, its sentence and, for too_long, the
// limit. The zero issue is none.
type issue struct {
	code FieldCode
	text string
	max  int64
}

func bad(code FieldCode, text string) issue { return issue{code: code, text: text} }

// tooLong is the issue of a value over limit; format says so, with the limit as its one verb.
func tooLong(limit int64, format string) issue {
	return issue{code: FieldTooLong, text: fmt.Sprintf(format, limit), max: limit}
}

// of is the issue as the problem of field.
func (i issue) of(field string) FieldProblem {
	return FieldProblem{Field: field, Code: i.code, Problem: i.text, Max: i.max}
}

// problems collects the field problems of one input, in the order they are found.
type problems []FieldProblem

func (p *problems) add(field string, i issue) {
	if i.text != "" {
		*p = append(*p, i.of(field))
	}
}

// refusal is the validation_failed refusal of the problems found, or nil when there are none.
func (p *problems) refusal(what string) error {
	if len(*p) == 0 {
		return nil
	}
	return &RefusalError{Code: CodeValidationFailed, Detail: "the " + what + " is not valid", Fields: *p}
}

// row is an entity's fields by name, in the model's order, as an event records them.
type row struct {
	names  []string
	values map[string]any
}

// rowChanges is what an event about a set-up row records (E-1): one item per field whose value
// differs; a nil before is a new row, with one item for each field it holds a value in.
func rowChanges(before *row, after row) []Change {
	var out []Change
	for _, name := range after.names {
		now := after.values[name]
		var was any
		if before != nil {
			was = before.values[name]
		}
		if (before == nil && now == nil) || (before != nil && sameValue(was, now)) {
			continue
		}
		out = append(out, Change{Field: name, Before: jsonOf(was), After: jsonOf(now)})
	}
	return out
}

// optional is the value of a nullable field for a row: nil, or what p points to.
func optional[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// sortedSet is s sorted with duplicates removed, never nil.
func sortedSet(s []string) []string {
	out := append([]string{}, s...)
	slices.Sort(out)
	return slices.Compact(out)
}
