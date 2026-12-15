package ops

import (
	"fmt"
	"maps"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The field groups task.create's inherit copies from the parent (PC-6, 05#7 task_create).
const (
	InheritClassification = "classification"
	InheritTags           = "tags"
	InheritLane           = "lane"
	InheritContract       = "contract"
)

// InheritGroups are the groups inherit takes, in the docs' order.
func InheritGroups() []string {
	return []string{InheritClassification, InheritTags, InheritLane, InheritContract}
}

// inheritFields names the fields of one group, or nil for a word that names none.
func inheritFields(group string) []string {
	switch group {
	case InheritClassification:
		return []string{"project", "repo", "area"}
	case InheritTags:
		return []string{"tags"}
	case InheritLane:
		return []string{"lane"}
	case InheritContract:
		return []string{"goal", "scope", "allowed_changes", "verification", "prohibited", "data_handling", "known_context", "deliverable", "escalation"}
	}
	return nil
}

// checkInherit refuses a group inherit does not know, and inherit without a parent to copy from.
func checkInherit(in TaskInput) error {
	if len(in.Inherit) == 0 {
		return nil
	}
	for _, g := range in.Inherit {
		if inheritFields(g) == nil {
			return inheritProblem(domain.FieldNotAllowed, fmt.Sprintf("%q is not a group: one of %s", g, strings.Join(InheritGroups(), ", ")))
		}
	}
	if p, ok := in.Fields[fieldParentID]; !ok || p == nil {
		return inheritProblem(domain.FieldNotAllowed, "needs parent_id: the parent the fields are copied from")
	}
	return nil
}

func inheritProblem(code domain.FieldCode, problem string) error {
	return &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: "the task input is not valid",
		Fields: []domain.FieldProblem{{Field: "inherit", Code: code, Problem: problem}},
	}
}

// inherit copies into fields each field of the groups asked for that the call does not set itself,
// from the parent as it is now: copied once, so later edits to either do not reach the other (PC-6).
// A field the parent holds no value in is left out.
func inherit(fields domain.Input, parent *domain.Task, groups []string) domain.Input {
	out := maps.Clone(fields)
	for _, g := range groups {
		for _, name := range inheritFields(g) {
			f, _ := domain.FieldNamed(name)
			if _, given := out[name]; given {
				continue
			}
			if v := f.Get(parent); v != nil && !emptyTags(v) {
				out[name] = v
			}
		}
	}
	return out
}

func emptyTags(v any) bool {
	tags, ok := v.([]string)
	return ok && len(tags) == 0
}
