package domain

import (
	"bytes"
	"slices"
	"time"

	"github.com/google/uuid"
)

// The link kinds of 02#7.
const (
	LinkDependsOn   = "depends_on"
	LinkDuplicateOf = "duplicate_of"
	LinkSupersedes  = "supersedes"
	LinkFollowUpOf  = "follow_up_of"
	LinkRelatedTo   = "related_to"
)

// The names of a link's fields (02#7), as the wire and the events carry them.
const (
	fieldFrom = "from"
	fieldTo   = "to"
	fieldNote = "note"
)

// Link relates two tasks (02#7, P-14). A related_to link has no direction and is kept with the
// smaller id as From, so the pair is one row (01#7.1).
type Link struct {
	ID        uuid.UUID
	From      uuid.UUID
	To        uuid.UUID
	Kind      string
	Note      *string
	CreatedBy uuid.UUID
	CreatedAt time.Time
}

// LinkInput is what link.add takes: the two tasks by id or key, the kind and the note.
type LinkInput struct {
	From string  `json:"from"`
	To   string  `json:"to"`
	Kind string  `json:"kind"`
	Note *string `json:"note,omitempty"`
}

// CheckLinkInput is the pure validation of link.add's input: both tasks named, the kind a value
// of its enum and the note one line of at most LineMax characters.
func CheckLinkInput(in LinkInput) error {
	var p problems
	for _, f := range []struct{ name, v string }{{fieldFrom, in.From}, {fieldTo, in.To}} {
		if f.v == "" {
			p.add(f.name, bad(FieldRequired, "is required: a task's id or key"))
		}
	}
	switch in.Kind {
	case LinkDependsOn, LinkDuplicateOf, LinkSupersedes, LinkFollowUpOf, LinkRelatedTo:
	case "":
		p.add(fieldKind, bad(FieldRequired, "is required"))
	default:
		p.add(fieldKind, bad(FieldNotAllowed, "must be one of depends_on, duplicate_of, supersedes, follow_up_of or related_to"))
	}
	p.add(fieldNote, lineProblem(in.Note, LineMax))
	return p.refusal("link")
}

// CheckLinkEnds is LK-1's first half: a task cannot link to itself, by id or by key.
func CheckLinkEnds(from, to uuid.UUID) error {
	if from != to {
		return nil
	}
	p := problems{bad(FieldNotAllowed, "names the same task as from: a task cannot link to itself (LK-1)").of(fieldTo)}
	return p.refusal("link")
}

// NewLink is l as it is stored: a related_to link keeps the smaller id first, and the time is
// the store's.
func NewLink(l Link) Link {
	if l.Kind == LinkRelatedTo && bytes.Compare(l.To[:], l.From[:]) < 0 {
		l.From, l.To = l.To, l.From
	}
	l.CreatedAt = StorageTime(l.CreatedAt)
	return l
}

// LinkChanges is what an event about a link records (E-1): each field it holds a value in, with
// before null for a new link, or after null for a removed one (LK-4: the event keeps what it was).
func LinkChanges(l Link, removed bool) []Change {
	r := row{
		names:  []string{"from_task_id", "to_task_id", fieldKind, fieldNote},
		values: map[string]any{"from_task_id": l.From.String(), "to_task_id": l.To.String(), fieldKind: l.Kind, fieldNote: optional(l.Note)},
	}
	changes := rowChanges(nil, r)
	if removed {
		for i := range changes {
			changes[i].Before, changes[i].After = changes[i].After, changes[i].Before
		}
	}
	return changes
}

// CycleRefusal is LK-2's refusal: the depends_on loop the link would close, as task keys in order,
// from the new link's from task round to it again.
func CycleRefusal(keys []string) error {
	return &RefusalError{
		Code: CodeCycle, Cycle: keys,
		Detail: "the depends_on link would close a loop (LK-2): " + joinArrow(keys),
	}
}

// DuplicateLinkRefusal is LK-1's second half: the pair already has a link of this kind.
func DuplicateLinkRefusal(existing uuid.UUID) error {
	return &RefusalError{
		Code: CodeDuplicate, Existing: existing.String(),
		Detail: "the two tasks already have a link of this kind (LK-1); use the existing one",
	}
}

// DependencyPath is the shortest chain of depends_on links from one task to another, both ends
// included, or nil when there is none: a walk breadth first, where next reads the tasks one task
// depends on. A link from the second task to the first would close a loop of this chain (LK-2).
func DependencyPath(from, to uuid.UUID, next func(uuid.UUID) ([]uuid.UUID, error)) ([]uuid.UUID, error) {
	came := map[uuid.UUID]uuid.UUID{from: uuid.Nil}
	for queue := []uuid.UUID{from}; len(queue) > 0; queue = queue[1:] {
		n := queue[0]
		if n == to {
			path := []uuid.UUID{}
			for ; n != uuid.Nil; n = came[n] {
				path = append(path, n)
			}
			slices.Reverse(path)
			return path, nil
		}
		deps, err := next(n)
		if err != nil {
			return nil, err
		}
		for _, d := range deps {
			if _, seen := came[d]; !seen {
				came[d] = n
				queue = append(queue, d)
			}
		}
	}
	return nil, nil
}

func joinArrow(keys []string) string {
	var b bytes.Buffer
	for i, k := range keys {
		if i > 0 {
			b.WriteString(" -> ")
		}
		b.WriteString(k)
	}
	return b.String()
}
