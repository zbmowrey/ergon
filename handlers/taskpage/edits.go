package taskpage

import (
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Field edits in the task page (roadmap row W5-07; 07#5 O-15): one field at a time with the
// version the page showed (task.update, OP-5), tags (task.tag, task.untag) and links (link.add,
// link.remove). A stale edit says so; the page reloads with the task as it is now and the editor
// keeps the text, so saving again applies it to the new version.

// The error keys of the edit forms; a field's editor uses KeyEdit + "_" + its name.
const (
	KeyEdit = "edit"
	KeyTags = "tags"
	KeyLink = "link"
)

// StaleEdit is what a stale edit says (FT-n: the page reloads, the text stays).
const StaleEdit = "Someone changed this task after you opened it. The page now shows the task as it is; your text is kept: save again to apply it."

// Editable is a field the page edits: its name, its kind (text, markdown or choice) and, for a
// choice, the values offered.
type Editable struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Options []string `json:"options,omitempty"`
}

// EditableFields are the fields the page edits, in the page's order: title, description,
// priority, lane, project and the work contract (02#4.7). lanes are the lane keys offered.
func EditableFields(lanes []string) []Editable {
	priority, _ := domain.EnumNamed("priority")
	out := []Editable{
		{Name: "title", Kind: "text"},
		{Name: "description", Kind: "markdown"},
		{Name: "priority", Kind: "choice", Options: priority.Values},
		{Name: "lane", Kind: "choice", Options: lanes},
		{Name: "project", Kind: "text"},
	}
	for _, f := range domain.TaskFields() {
		if f.Section == "4.7" {
			out = append(out, Editable{Name: f.Name, Kind: "markdown"})
		}
	}
	return out
}

func editableNames() []string {
	out := []string{}
	for _, e := range EditableFields(nil) {
		out = append(out, e.Name)
	}
	return out
}

// FieldForm is one field's editor: the field, its new value (empty clears it), the version, and
// the reason the dialog prompts for (O-15 criterion 5: optional, recorded empty when left blank).
type FieldForm struct {
	Field   string `json:"field"`
	Value   string `json:"value"`
	Version string `json:"version"`
	Reason  string `json:"reason"`
}

// Rules requires a field the page edits and a version.
func (f *FieldForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Field, rule.Required, rule.In(editableNames()...)),
		rule.Field(&f.Version, rule.Required),
	)
}

// Edit changes one field (task.update with expected_version). An empty value clears the field.
func Edit(r *web.Request) *web.Response {
	form, err := r.Validate[FieldForm]()
	if err != nil {
		return web.Fail(err)
	}
	key, errKey := r.PathValue("key"), KeyEdit+"_"+form.Field
	version, err := strconv.ParseInt(form.Version, 10, 64)
	if err != nil {
		return say(errKey, "The page sent no version of the task. Reload and try again.")
	}
	var value any
	if v := text(form.Value); v != nil {
		value = *v
	}
	in := ops.TaskUpdate{Task: key, Fields: domain.Input{form.Field: value}, ExpectedVersion: &version, Reason: text(form.Reason)}
	if _, err = services.From(r).Core.UpdateTask(r.Context(), frame.Caller(r), in); err != nil {
		if ref, ok := domain.RefusalOf(err); ok && ref.Code == domain.CodeVersionConflict {
			return stale(errKey, ref.ChangedFields)
		}
		return refused(errKey, err)
	}
	return web.Redirect("/t/" + key)
}

// stale is a stale edit (BG-2): the sentence under the editor's key, and under its key + "_changed"
// the fields changed since the page loaded, comma separated, so the editor can show each one now
// beside the owner's text and offer "apply mine on top" or "discard mine".
func stale(key string, changed []string) *web.Response {
	errs := validation.Errors{{Field: key, Messages: []string{StaleEdit}}}
	if len(changed) > 0 {
		errs = append(errs, validation.FieldError{Field: key + "_changed", Messages: []string{strings.Join(changed, ",")}})
	}
	return web.Fail(&web.InputError{Fields: errs})
}

// say is one form's error, in the page's own words.
func say(key, words string) *web.Response {
	return web.Fail(&web.InputError{Fields: validation.Errors{{Field: key, Messages: []string{words}}}})
}

// TagsForm adds (tag) or takes away (untag) tags, names separated by commas or spaces.
type TagsForm struct {
	Op    string `json:"op"`
	Names string `json:"names"`
}

// Rules requires tag or untag and a name.
func (f *TagsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Op, rule.Required, rule.In("tag", "untag")),
		rule.Field(&f.Names, rule.Required),
	)
}

// Tags adds or takes away tags (task.tag, task.untag).
func Tags(r *web.Request) *web.Response {
	form, err := r.Validate[TagsForm]()
	if err != nil {
		return web.Fail(err)
	}
	key, core, caller := r.PathValue("key"), services.From(r).Core, frame.Caller(r)
	in := ops.TaskTagInput{Task: key, Names: strings.FieldsFunc(form.Names, func(c rune) bool { return c == ',' || c == ' ' })}
	if form.Op == "tag" {
		_, err = core.TagTask(r.Context(), caller, in)
	} else {
		_, err = core.UntagTask(r.Context(), caller, in)
	}
	if err != nil {
		return refused(KeyTags, err)
	}
	return web.Redirect("/t/" + key)
}

// LinkForm relates this task to another: the other task, the kind, the note, and whether the
// link points from the other task to this one (inbound).
type LinkForm struct {
	Other   string `json:"other"`
	Kind    string `json:"kind"`
	Note    string `json:"note"`
	Inbound string `json:"inbound"` // a checkbox: any value is on
}

// LinkKinds are the kinds of 02#7, in the order the page offers them.
func LinkKinds() []string {
	return []string{domain.LinkDependsOn, domain.LinkRelatedTo, domain.LinkFollowUpOf, domain.LinkDuplicateOf, domain.LinkSupersedes}
}

// Rules requires the other task and a kind.
func (f *LinkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Other, rule.Required),
		rule.Field(&f.Kind, rule.Required, rule.In(LinkKinds()...)),
	)
}

// Link adds a link (link.add).
func Link(r *web.Request) *web.Response {
	form, err := r.Validate[LinkForm]()
	if err != nil {
		return web.Fail(err)
	}
	key := r.PathValue("key")
	link := domain.LinkInput{From: key, To: strings.TrimSpace(form.Other), Kind: form.Kind, Note: text(form.Note)}
	if form.Inbound != "" {
		link.From, link.To = link.To, link.From
	}
	if _, err = services.From(r).Core.AddLink(r.Context(), frame.Caller(r), ops.LinkAdd{Link: link}); err != nil {
		return refused(KeyLink, err)
	}
	return web.Redirect("/t/" + key)
}

// UnlinkForm names the link to remove.
type UnlinkForm struct {
	Link string `json:"link"`
}

// Rules requires the link.
func (f *UnlinkForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Link, rule.Required))
}

// Unlink removes a link (link.remove).
func Unlink(r *web.Request) *web.Response {
	form, err := r.Validate[UnlinkForm]()
	if err != nil {
		return web.Fail(err)
	}
	key := r.PathValue("key")
	if _, err = services.From(r).Core.RemoveLink(r.Context(), frame.Caller(r), ops.LinkRemove{Link: form.Link}); err != nil {
		return refused(KeyLink, err)
	}
	return web.Redirect("/t/" + key)
}

// laneKeys are the keys of the lanes not archived, for the lane editor (none when they cannot be read).
func (rd *reader) laneKeys() []string {
	lanes, _ := rd.core.ListLanes(rd.ctx, rd.caller, false)
	out := make([]string, 0, len(lanes))
	for _, l := range lanes {
		out = append(out, l.Key)
	}
	slices.Sort(out)
	return out
}
