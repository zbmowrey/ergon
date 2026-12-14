package domain

import (
	"fmt"
	"slices"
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

// TagName is a tag's stored name: lower case, without the spaces around it (02#6, P-06
// criterion 2), so names that differ only in case or those spaces are one tag.
func TagName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// fieldNames is task.tag's and task.untag's argument (04#5; MCP's tags maps to it, as W2-23 maps
// task_list's names to REST's).
const fieldNames = "names"

// TagNamesMax is how many names one task.tag or task.untag takes (05#7.1: 1 to 30).
const TagNamesMax = TagsMax

// CheckTagNames is the pure validation of task.tag's and task.untag's names: 1 to 30, each a
// tag name (02#6).
func CheckTagNames(names []string) error {
	var p problems
	switch {
	case len(names) == 0:
		p.add(fieldNames, bad(FieldRequired, "needs at least one tag name"))
	case len(names) > TagNamesMax:
		p.add(fieldNames, issue{code: FieldTooLong, text: fmt.Sprintf("has %d names; at most %d are allowed", len(names), TagNamesMax), max: TagNamesMax})
	default:
		p.add(fieldNames, checkTags(names, TagNamesMax))
	}
	return p.refusal("task")
}

// TagTask is a task's tag set with names added (add) or taken away (!add), stored as a tag set
// is: lower case, sorted, without repeats. A name the set already holds, or does not hold when
// taking away, changes nothing (04#5: an unchanged set is not an error).
func TagTask(have, names []string, add bool) []string {
	if add {
		return tagSet(append(slices.Clone(have), names...))
	}
	drop := tagSet(names)
	return slices.DeleteFunc(tagSet(have), func(n string) bool { _, found := slices.BinarySearch(drop, n); return found })
}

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
