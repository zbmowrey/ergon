package domain

import (
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// View is a saved view (docs/07-dashboard-views.md section 8): the address of the List, the Board
// or another page under a name, so the owner can open it again. Builtin marks the three views
// Ergon ships (SV-4); one of those is hidden by view.delete, never removed. Hidden is a column of
// its own for that, beside 07#8's fields (decision W6-03a).
type View struct {
	ID        uuid.UUID
	Slug      string
	Name      string
	Kind      ViewKind
	Query     string
	IsDefault bool
	Position  int64
	Builtin   bool
	Hidden    bool
	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int64
}

// ViewKind is the page a view opens (07#8).
type ViewKind string

// The view kinds.
const (
	ViewList    ViewKind = "list"
	ViewBoard   ViewKind = "board"
	ViewFlow    ViewKind = "flow"
	ViewWaiting ViewKind = "waiting"
	ViewWorkers ViewKind = "workers"
)

// ViewKinds returns every view kind, in 07#8's order.
func ViewKinds() []ViewKind {
	return []ViewKind{ViewList, ViewBoard, ViewFlow, ViewWaiting, ViewWorkers}
}

// The limits of a view: a name of at most 80 characters (07#8), and a query no longer than an
// address a browser keeps without trouble.
const (
	ViewNameMax  = 80
	ViewQueryMax = 2000
)

// fieldPosition is a lane's or a view's place in its menu.
const fieldPosition = "position"

// The built-in views' ids and when the migration wrote them (SV-4; decision W6-03b).
const (
	viewStuckID  = "00000000-0000-4000-8000-000000000201"
	viewActiveID = "00000000-0000-4000-8000-000000000202"
	viewOpenID   = "00000000-0000-4000-8000-000000000203"
)

// ViewsBuiltAt is when migration 0024 wrote the built-in views: its created_at and updated_at.
func ViewsBuiltAt() time.Time { return time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC) }

// BuiltinViews are the three views the migration writes (SV-4), in menu order: Stuck (attention
// stuck, longest in status first), Active (the Board from claimed to in review, swimlanes by lane)
// and All open (the List in its default order). at is when they were written.
func BuiltinViews(at time.Time) []View {
	v := func(id, slug, name string, kind ViewKind, query string, pos int64) View {
		return View{
			ID: uuid.MustParse(id), Slug: slug, Name: name, Kind: kind, Query: query, Position: pos,
			Builtin: true, CreatedAt: at, UpdatedAt: at, Version: 1,
		}
	}
	return []View{
		v(viewStuckID, "stuck", "Stuck", ViewList, "attention=stuck&sort=status_changed_at", 0),
		v(viewActiveID, "active", "Active", ViewBoard, "status=claimed,in_progress,needs_owner,blocked,in_review&by=lane", 1),
		v(viewOpenID, "all-open", "All open", ViewList, "", 2),
	}
}

// ViewSave is what view.save takes: no id for a new view; the id and the version read for one it
// replaces (07#8, O-12 criterion 2). Hidden shows or hides the view in the menu.
type ViewSave struct {
	ID              *uuid.UUID `json:"id,omitempty"`
	Name            string     `json:"name"`
	Kind            ViewKind   `json:"kind"`
	Query           string     `json:"query"`
	Hidden          bool       `json:"hidden"`
	ExpectedVersion *int64     `json:"expected_version,omitempty"`
}

// CheckViewSave is the pure validation of view.save's input: a name of one line that makes a slug,
// a kind of 07#8, a query string that parses and has no leading "?", and expected_version with an
// id (and only with one).
func CheckViewSave(in ViewSave) error {
	var p problems
	p.add(fieldName, lineProblem(&in.Name, ViewNameMax))
	if !p.has(fieldName) && ViewSlug(in.Name) == "" {
		p.add(fieldName, bad(FieldMalformed, "must hold a letter or a digit, for the view's address"))
	}
	if !isViewKind(in.Kind) {
		p.add(fieldKind, bad(FieldNotAllowed, "must be one of list, board, flow, waiting, workers"))
	}
	p.add("query", queryProblem(in.Query))
	switch {
	case in.ID != nil && in.ExpectedVersion == nil:
		p.add("expected_version", bad(FieldRequired, "is required to replace a view (07#8)"))
	case in.ID == nil && in.ExpectedVersion != nil:
		p.add("expected_version", bad(FieldNotAllowed, "is for replacing a view; a new view has no version yet"))
	case in.ExpectedVersion != nil && *in.ExpectedVersion < 1:
		p.add("expected_version", bad(FieldOutOfRange, "must be at least 1"))
	}
	return p.refusal("view")
}

func isViewKind(k ViewKind) bool {
	return slices.Contains(ViewKinds(), k)
}

func queryProblem(q string) issue {
	switch {
	case !utf8.ValidString(q):
		return bad(FieldMalformed, notUTF8)
	case len(q) > ViewQueryMax:
		return tooLong(ViewQueryMax, "must be at most %d bytes")
	case strings.HasPrefix(q, "?") || strings.ContainsAny(q, "\r\n#"):
		return bad(FieldMalformed, "must be the query string of an address, without ?, # or a line break")
	}
	values, err := url.ParseQuery(q)
	if err != nil {
		return bad(FieldMalformed, "must be a query string that parses")
	}
	for name, all := range values {
		if Unstorable(name) || slices.ContainsFunc(all, Unstorable) {
			return bad(FieldMalformed, "must hold no escaped NUL or bytes that are not UTF-8") // %00, %FF: it would open to 400
		}
	}
	return issue{}
}

// ViewSlug is the address word of a name (07#8, /views/<slug>): lower case, each run of anything
// but a letter or digit made one hyphen, none at either end; "" when the name has no letter or
// digit. Two names with one slug are one name to the menu, so a slug in use is a name in use.
func ViewSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	return b.String()
}

// NewView is the view a checked view.save without an id makes, with id, last in the menu after
// others, at now. A name whose slug another view has is refused duplicate (O-12 criterion 4).
func NewView(in ViewSave, others []View, id uuid.UUID, now time.Time) (View, error) {
	if err := slugFree(in.Name, uuid.Nil, others); err != nil {
		return View{}, err
	}
	var last int64 = -1
	for _, o := range others {
		last = max(last, o.Position)
	}
	return View{
		ID: id, Slug: ViewSlug(in.Name), Name: in.Name, Kind: in.Kind, Query: in.Query, Position: positionAfter(last),
		Hidden: in.Hidden, CreatedAt: now, UpdatedAt: now, Version: 1,
	}, nil
}

// ReplaceView is before with a checked view.save's name, kind, query and hidden, and reports
// whether anything changed. The version read must be before's (version_conflict), and the name
// must not be another view's (duplicate).
func ReplaceView(before View, in ViewSave, others []View, now time.Time) (View, bool, error) {
	if in.ExpectedVersion != nil && *in.ExpectedVersion != before.Version {
		return View{}, false, &RefusalError{
			Code: CodeVersionConflict, Entity: EntityView,
			Detail: "the view " + before.Name + " changed since it was read; read it again",
		}
	}
	if err := slugFree(in.Name, before.ID, others); err != nil {
		return View{}, false, err
	}
	after := before
	after.Name, after.Slug, after.Kind, after.Query, after.Hidden = in.Name, ViewSlug(in.Name), in.Kind, in.Query, in.Hidden
	if after.Hidden {
		after.IsDefault = false
	}
	return touched(before, after, now)
}

// HideView is view.delete on a built-in view (SV-4): hidden and no longer the default. It reports
// whether that changed anything.
func HideView(v View, now time.Time) (View, bool, error) {
	after := v
	after.Hidden, after.IsDefault = true, false
	return touched(v, after, now)
}

// MakeDefault is v as the default view, and reports whether that changed anything. A hidden view
// cannot be the default: the menu would not show what / opens.
func MakeDefault(v View, now time.Time) (View, bool, error) {
	if v.Hidden {
		return View{}, false, invalid("view", v.Name+" is hidden; show it before making it the default")
	}
	after := v
	after.IsDefault = true
	return touched(v, after, now)
}

// UnsetDefault is v no longer the default, for the view another one replaces as the default.
func UnsetDefault(v View, now time.Time) (View, bool) {
	after := v
	after.IsDefault = false
	out, changed, _ := touched(v, after, now)
	return out, changed
}

// MoveView is v at position in the menu (view.move), and reports whether that changed anything.
// Only v moves: the menu is in order of position and then name, so no other view changes.
func MoveView(v View, position int64, now time.Time) (View, bool, error) {
	if position < 0 {
		return View{}, false, invalid(fieldPosition, "must be at least 0")
	}
	after := v
	after.Position = position
	return touched(v, after, now)
}

// touched is after with its time and version moved on when it differs from before.
func touched(before, after View, now time.Time) (View, bool, error) {
	if len(ViewChanges(&before, &after)) == 0 {
		return before, false, nil
	}
	after.UpdatedAt, after.Version = now, before.Version+1
	return after, true, nil
}

func slugFree(name string, self uuid.UUID, others []View) error {
	slug := ViewSlug(name)
	for _, o := range others {
		if o.ID != self && o.Slug == slug {
			return &RefusalError{
				Code: CodeDuplicate, Entity: EntityView,
				Detail: "a view named " + o.Name + " exists; replace it or choose another name",
				Fields: []FieldProblem{{Field: fieldName, Code: FieldTaken, Problem: "is the name of another view"}},
			}
		}
	}
	return nil
}

// ViewChanges is what an event about a view records (E-1): the fields that differ. A nil before
// is a new view; a nil after is a view removed, every field it held going to null.
func ViewChanges(before, after *View) []Change {
	switch {
	case before == nil:
		return rowChanges(nil, viewRow(*after))
	case after == nil:
		b, gone := viewRow(*before), viewRow(View{})
		for k := range gone.values {
			gone.values[k] = nil
		}
		return rowChanges(&b, gone)
	}
	b := viewRow(*before)
	return rowChanges(&b, viewRow(*after))
}

func viewRow(v View) row {
	return row{
		names: []string{"slug", fieldName, fieldKind, "query", "is_default", fieldPosition, "hidden"},
		values: map[string]any{
			"slug": v.Slug, fieldName: v.Name, fieldKind: string(v.Kind), "query": v.Query, "is_default": v.IsDefault,
			fieldPosition: v.Position, "hidden": v.Hidden,
		},
	}
}
