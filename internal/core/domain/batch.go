package domain

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The members of one task.create_batch item beside the task's fields (02#16.2, 04#6.1).
const (
	BatchItems     = "items"
	BatchLocalName = "local_name"
	BatchParent    = "parent"
	BatchLinks     = "links"
	// LocalNameMax is the longest local name, in characters.
	LocalNameMax = 100
)

// BatchLink is one link an item of a batch makes from its task: To is a task's id or key, or
// "@name" for another item of the batch.
type BatchLink struct {
	Kind string  `json:"kind"`
	To   string  `json:"to"`
	Note *string `json:"note,omitempty"`
}

// BatchItem is one task of task.create_batch: its local name, its fields as task.create takes
// them, and its parent and links, each of which may name another item as "@name" (P-05).
type BatchItem struct {
	LocalName string      `json:"local_name"`
	Fields    Input       `json:"fields"`
	Parent    *string     `json:"parent,omitempty"`
	Links     []BatchLink `json:"links,omitempty"`
}

// LocalRef reports the local name ref names when it is an "@name" reference.
func LocalRef(ref string) (string, bool) { return strings.CutPrefix(ref, "@") }

// ItemField is the name of a member of item i in a refusal: items/i/member, a JSON Pointer
// without its leading slash (API-15 once an input nests; decision W3-07b).
func ItemField(i int, member string) string {
	return BatchItems + "/" + strconv.Itoa(i) + "/" + member
}

// CheckBatch is the pure validation of a batch (P-05 criterion 2): 1 to BatchMax items, each with
// a local name of its own, fields as task.create checks them, and every "@name" naming another
// item. Every problem of every item is named in one refusal, by item and field.
func CheckBatch(items []BatchItem, w Writer) error {
	var p problems
	switch {
	case len(items) == 0:
		p.add(BatchItems, bad(FieldRequired, "needs 1 to 50 tasks"))
	case len(items) > BatchMax:
		p.add(BatchItems, tooLong(BatchMax, "holds more than %d tasks"))
	}
	names := map[string]int{}
	for i, it := range items {
		p.add(ItemField(i, BatchLocalName), localNameIssue(it.LocalName, names))
		if _, seen := names[it.LocalName]; !seen {
			names[it.LocalName] = i
		}
	}
	for i, it := range items {
		p = append(p, itemProblems(i, it, names, w)...)
	}
	if err := p.refusal("batch"); err != nil {
		return err
	}
	_, err := BatchOrder(items)
	return err
}

func localNameIssue(name string, seen map[string]int) issue {
	switch _, taken := seen[name]; {
	case strings.TrimSpace(name) == "":
		return bad(FieldRequired, "is required: a name other items can refer to as @name")
	case utf8.RuneCountInString(name) > LocalNameMax:
		return tooLong(LocalNameMax, "is longer than %d characters")
	case strings.HasPrefix(name, "@"):
		return bad(FieldMalformed, "must not start with @: other items add the @")
	case taken:
		return bad(FieldTaken, "names an earlier item too: each local name is used once")
	}
	return issue{}
}

// itemProblems are item i's field problems, named by item and field.
func itemProblems(i int, it BatchItem, names map[string]int, w Writer) []FieldProblem {
	var p problems
	if r, ok := RefusalOf(CheckNewTask(it.Fields, w)); ok {
		p = append(p, r.Fields...)
	}
	if it.Parent != nil {
		if _, both := it.Fields["parent_id"]; both {
			p.add(BatchParent, bad(FieldNotAllowed, "and parent_id name the parent twice: give one"))
		}
		p.add(BatchParent, localIssue(*it.Parent, i, names))
	}
	for j, l := range it.Links {
		prefix := BatchLinks + "/" + strconv.Itoa(j) + "/"
		if r, ok := RefusalOf(CheckLinkInput(LinkInput{From: "@", To: l.To, Kind: l.Kind, Note: l.Note})); ok {
			for _, f := range r.Fields {
				f.Field = prefix + f.Field
				p = append(p, f)
			}
		}
		if l.To != "" {
			p.add(prefix+fieldTo, localIssue(l.To, i, names))
		}
	}
	out := make([]FieldProblem, 0, len(p))
	for _, f := range p {
		f.Field = ItemField(i, f.Field)
		f.Problem = fmt.Sprintf("item %q: %s", it.LocalName, f.Problem)
		out = append(out, f)
	}
	return out
}

// localIssue checks an "@name" reference of item i: it must name another item.
func localIssue(ref string, i int, names map[string]int) issue {
	name, local := LocalRef(ref)
	if !local {
		return issue{}
	}
	switch j, ok := names[name]; {
	case !ok:
		return bad(FieldNoSuchRow, "names no item of the batch: "+ref)
	case j == i:
		return bad(FieldNotAllowed, "names the item itself: a task cannot be its own parent or link to itself")
	}
	return issue{}
}

// BatchOrder is the order to file a batch's items in: each item after the item its parent names,
// otherwise in input order. A parent loop inside the batch is refused (no task its own ancestor).
func BatchOrder(items []BatchItem) ([]int, error) {
	names := make(map[string]int, len(items))
	for i, it := range items {
		names[it.LocalName] = i
	}
	parentOf := func(i int) (int, bool) {
		if items[i].Parent == nil {
			return 0, false
		}
		name, local := LocalRef(*items[i].Parent)
		j, ok := names[name]
		return j, local && ok
	}
	const (
		unseen = iota
		visiting
		done
	)
	state := make([]int, len(items))
	order := make([]int, 0, len(items))
	var visit func(i int) error
	visit = func(i int) error {
		switch state[i] {
		case done:
			return nil
		case visiting:
			p := problems{bad(FieldNotAllowed, fmt.Sprintf("item %q: its parents loop back to it: no task is its own ancestor", items[i].LocalName)).of(ItemField(i, BatchParent))}
			return p.refusal("batch")
		}
		state[i] = visiting
		if j, ok := parentOf(i); ok {
			if err := visit(j); err != nil {
				return err
			}
		}
		state[i] = done
		order = append(order, i)
		return nil
	}
	for i := range items {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return order, nil
}
