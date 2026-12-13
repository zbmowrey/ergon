package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// Tag is a label on tasks (docs/02-domain-model.md section 6). It is created the first time a
// task uses it; the id is what its events point at. A nullable field is a pointer.
type Tag struct {
	ID          uuid.UUID
	Name        string
	Description *string
	Color       *string
	CreatedAt   time.Time
}

// TagPatch is what tag.update takes: description and color, each present to set it and null to
// clear it (OP-6). A field left out is left as it is.
type TagPatch map[string]*string

// CheckTagPatch is the pure validation of tag.update's input: only description (one line) and
// color (#rrggbb, for the dashboard) may be written; name and created_at are not writable.
func CheckTagPatch(in TagPatch) error {
	var p problems
	for _, name := range sortedSet(keysOf(in)) {
		v := in[name]
		switch name {
		case fieldDescription:
			p.add(name, lineProblem(v, LineMax))
		case fieldColor:
			if v != nil && !colorValid(*v) {
				p.add(name, bad(FieldMalformed, "must be a colour as #rrggbb"))
			}
		case fieldName, "created_at":
			return &RefusalError{
				Code: CodeFieldNotWritable, Detail: name + " is not writable",
				Fields: []FieldProblem{{Field: name, Code: FieldNotWritable, Problem: "is not writable"}},
			}
		default:
			p.add(name, bad(FieldUnknown, "is not a field of a tag"))
		}
	}
	return p.refusal("tag")
}

// UpdateTag applies a checked patch to t.
func UpdateTag(t Tag, in TagPatch) Tag {
	if v, ok := in[fieldDescription]; ok {
		t.Description = v
	}
	if v, ok := in[fieldColor]; ok {
		t.Color = v
	}
	return t
}

// TagName is a tag's stored name: lower case (02#6).
func TagName(name string) string { return strings.ToLower(name) }

// TagChanges is what an event about a tag records (E-1): the fields that differ.
func TagChanges(before, after Tag) []Change {
	b := tagRow(before)
	return rowChanges(&b, tagRow(after))
}

func tagRow(t Tag) row {
	return row{
		names:  []string{fieldDescription, fieldColor},
		values: map[string]any{fieldDescription: optional(t.Description), fieldColor: optional(t.Color)},
	}
}

func colorValid(s string) bool {
	if len(s) != len("#rrggbb") || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

func keysOf(m TagPatch) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
