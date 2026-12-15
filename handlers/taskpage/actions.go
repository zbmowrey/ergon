package taskpage

import (
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// The task page's actions (roadmap row W5-05; 07#5 O-14, O-15 core): a new task, a comment, a
// change of status with a reason, and a move up or down in the one order. Each is the catalogue
// operation's core function (V-1). A refusal comes back as the form's error in plain words (BG-5),
// under the key of the form that sent it, so the page shows it beside that form.

// The error keys of the page's forms.
const (
	KeyCreate  = "form"
	KeyComment = "comment"
	KeyStatus  = "status"
	KeyMove    = "move"
)

// Menu is the status operations the page offers, in the order the menu lists them.
func Menu() []string {
	return []string{
		domain.OpTaskReady, domain.OpTaskUnready, domain.OpTaskBlock, domain.OpTaskUnblock,
		domain.OpTaskClose, domain.OpTaskDrop, domain.OpTaskReopen, domain.OpTaskDelete, domain.OpTaskRestore,
	}
}

// MenuFor is the status menu for a task in status s, derived on the server from the transition
// table (FT-m, V-2: until task.get carries available_operations), with delete on a closed task
// and restore on a deleted one (02#13.7, O15_AC6).
func MenuFor(s domain.Status, deleted bool) []string {
	allowed := slices.Clone(domain.AllowedFrom(s))
	switch {
	case deleted:
		allowed = append(allowed, domain.OpTaskRestore)
	case !s.Open():
		allowed = append(allowed, domain.OpTaskDelete)
	}
	out := []string{}
	for _, op := range Menu() {
		if slices.Contains(allowed, op) {
			out = append(out, op)
		}
	}
	return out
}

// refused is a refusal of one form, in words, as the page's validation errors.
func refused(key string, err error) *web.Response {
	sentence, ok := Words(err)
	if !ok {
		return web.Fail(err)
	}
	return web.Fail(&web.InputError{Fields: validation.Errors{{Field: key, Messages: []string{sentence}}}})
}

// Words is a refusal as a sentence for the owner (BG-5), and false for an error that is not one.
func Words(err error) (string, bool) {
	r, ok := domain.RefusalOf(err)
	if !ok {
		return "", false
	}
	switch r.Code { //nolint:exhaustive // the codes with words of their own; any other says its detail and fields
	case domain.CodeInvalidTransition:
		can := "nothing"
		if len(r.Allowed) > 0 {
			can = strings.Join(r.Allowed, ", ")
		}
		return "A task that is " + string(r.Status) + " cannot do that. From " + string(r.Status) + " it can: " + can + ".", true
	case domain.CodeTaskHeld:
		return "Someone is working on this task (" + r.Holder + "), so it cannot change now. Wait for the attempt to end, or release it.", true
	case domain.CodeVersionConflict:
		return "The task changed since this page was loaded. Reload and try again.", true
	case domain.CodeNotReady:
		return "The task is not ready to start yet; it lacks: " + strings.Join(r.Missing, ", ") + ".", true
	case domain.CodeForbidden:
		return "You may not do that (it needs the " + string(r.Capability) + " capability).", true
	}
	parts := []string{sentence(r.Detail)}
	for _, f := range r.Fields {
		parts = append(parts, sentence(strings.ReplaceAll(f.Field, "_", " ")+": "+f.Problem))
	}
	return strings.Join(parts, " "), true
}

func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// text is a form value, or nil when it is empty.
func text(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

// NewTask is the new task form's fields.
type NewTask struct {
	Title       string `json:"title"`
	OwnerWords  string `json:"owner_words"`
	Description string `json:"description"`
}

// Rules requires a title.
func (f *NewTask) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Title, rule.Required))
}

// New shows the new task form.
func New(*web.Request) *web.Response {
	return inertia.Render("NewTask")
}

// Create files a task (task.create) in the inbox and opens its page, where the status menu readies it.
func Create(r *web.Request) *web.Response {
	form, err := r.Validate[NewTask]()
	if err != nil {
		return web.Fail(err)
	}
	core, caller := services.From(r).Core, frame.Caller(r)
	in := domain.Input{"title": strings.TrimSpace(form.Title)}
	if w := text(form.OwnerWords); w != nil {
		in["owner_words"] = *w
	}
	if d := text(form.Description); d != nil {
		in["description"] = *d
	}
	t, err := core.CreateTask(r.Context(), caller, ops.TaskInput{Fields: in})
	if err != nil {
		return refused(KeyCreate, err)
	}
	return web.Redirect("/t/" + t.Key)
}

// CommentForm is the comment box: the text and its kind (note when empty).
type CommentForm struct {
	Body string `json:"body"`
	Kind string `json:"kind"`
}

// Rules requires the text.
func (f *CommentForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required))
}

// Comment adds a comment to the task (comment.add).
func Comment(r *web.Request) *web.Response {
	form, err := r.Validate[CommentForm]()
	if err != nil {
		return web.Fail(err)
	}
	key := r.PathValue("key")
	in := ops.CommentAdd{Task: key, Comment: domain.CommentInput{Body: &form.Body, Kind: text(form.Kind)}}
	if _, err = services.From(r).Core.AddComment(r.Context(), frame.Caller(r), in); err != nil {
		return refused(KeyComment, err)
	}
	return web.Redirect("/t/" + key)
}

// CommentEditForm is one comment's editor: the comment, its new words and the version the page showed.
type CommentEditForm struct {
	Comment string `json:"comment"`
	Body    string `json:"body"`
	Version string `json:"version"`
}

// Rules requires the comment, the words and the version.
func (f *CommentEditForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Comment, rule.Required),
		rule.Field(&f.Body, rule.Required),
		rule.Field(&f.Version, rule.Required),
	)
}

// StaleComment is what a stale comment edit says (FT-n: the page reloads, the text stays).
const StaleComment = "This comment was edited after you opened it. The page now shows it as it is; your text is kept: save again to replace it."

// CommentEdit replaces a comment's words (comment.edit with the comment's version). The old words
// stay in the task's history.
func CommentEdit(r *web.Request) *web.Response {
	form, err := r.Validate[CommentEditForm]()
	if err != nil {
		return web.Fail(err)
	}
	key, errKey := r.PathValue("key"), KeyComment+"_"+form.Comment
	version, err := strconv.ParseInt(form.Version, 10, 64)
	if err != nil {
		return say(errKey, "The page sent no version of the comment. Reload and try again.")
	}
	in := ops.CommentEdit{Comment: form.Comment, Body: &form.Body, ExpectedVersion: &version}
	if _, err = services.From(r).Core.EditComment(r.Context(), frame.Caller(r), in); err != nil {
		if ref, ok := domain.RefusalOf(err); ok && ref.Code == domain.CodeVersionConflict {
			return say(errKey, StaleComment)
		}
		return refused(errKey, err)
	}
	return web.Redirect("/t/" + key)
}

// StatusForm is the status menu: the operation, the reason, and what some operations take besides.
type StatusForm struct {
	Op         string `json:"op"`
	Reason     string `json:"reason"`
	BlockedOn  string `json:"blocked_on"`
	Resolution string `json:"resolution"`
	OtherTask  string `json:"other_task"`
	Ready      string `json:"ready"` // a checkbox: any value is on
}

// Rules requires an operation of the menu.
func (f *StatusForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Op, rule.Required, rule.In(Menu()...)))
}

// Status changes the task's status by the operation chosen, with the reason given.
func Status(r *web.Request) *web.Response {
	form, err := r.Validate[StatusForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err = changeStatus(r, r.PathValue("key"), form); err != nil {
		return refused(KeyStatus, err)
	}
	return web.Redirect("/t/" + r.PathValue("key"))
}

func changeStatus(r *web.Request, key string, f StatusForm) error {
	core, caller, ctx, reason := services.From(r).Core, frame.Caller(r), r.Context(), text(f.Reason)
	var err error
	switch f.Op {
	case domain.OpTaskReady:
		_, err = core.ReadyTask(ctx, caller, ops.TaskReady{Task: key, Reason: reason})
	case domain.OpTaskUnready:
		_, err = core.UnreadyTask(ctx, caller, ops.TaskUnready{Task: key, Reason: reason})
	case domain.OpTaskBlock:
		_, err = core.BlockTask(ctx, caller, ops.TaskBlock{Task: key, Reason: reason, BlockedOn: text(f.BlockedOn)})
	case domain.OpTaskUnblock:
		_, err = core.UnblockTask(ctx, caller, ops.TaskUnblock{Task: key, Reason: reason})
	case domain.OpTaskClose:
		_, err = core.CloseTask(ctx, caller, ops.TaskClose{Task: key, Reason: reason})
	case domain.OpTaskDrop:
		drop := domain.DropInput{Resolution: domain.Resolution(f.Resolution), OtherTask: text(f.OtherTask)}
		_, err = core.DropTask(ctx, caller, ops.TaskDrop{Task: key, Drop: drop, Reason: reason})
	case domain.OpTaskReopen:
		_, err = core.ReopenTask(ctx, caller, ops.TaskReopen{Task: key, Ready: f.Ready != "", Reason: reason})
	case domain.OpTaskDelete:
		_, err = core.DeleteTask(ctx, caller, ops.TaskDeletion{Task: key, Reason: reason})
	case domain.OpTaskRestore:
		_, err = core.RestoreTask(ctx, caller, ops.TaskDeletion{Task: key, Reason: reason})
	}
	return err
}

// MoveForm is a move up or down, with the version the page showed (OP-5).
type MoveForm struct {
	Direction string `json:"direction"`
	Version   string `json:"version"`
}

// Rules requires up or down.
func (f *MoveForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Direction, rule.Required, rule.In("up", "down")))
}

// Move puts the task one place up (before the task above it) or down (after the task below it)
// in the one order, among the tasks of its status (task.move). At the top or bottom it says so.
func Move(r *web.Request) *web.Response {
	form, err := r.Validate[MoveForm]()
	if err != nil {
		return web.Fail(err)
	}
	core, caller, ctx, key := services.From(r).Core, frame.Caller(r), r.Context(), r.PathValue("key")
	t, err := core.GetTask(ctx, caller, key)
	if err != nil {
		return refused(KeyMove, err)
	}
	above, below, err := neighbours(r, t)
	if err != nil {
		return refused(KeyMove, err)
	}
	var place domain.MoveInput
	switch {
	case form.Direction == "up" && above != "":
		place.Before = &above
	case form.Direction == "down" && below != "":
		place.After = &below
	default:
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: KeyMove, Messages: []string{"The task is already at the " + map[string]string{"up": "top", "down": "bottom"}[form.Direction] + " of its status."}}}})
	}
	version, verr := strconv.ParseInt(form.Version, 10, 64)
	if verr != nil {
		version = t.Version
	}
	if _, err = core.MoveTask(ctx, caller, ops.TaskMove{Task: t.Key, Move: place, ExpectedVersion: &version}); err != nil {
		return refused(KeyMove, err)
	}
	return web.Redirect("/t/" + t.Key)
}

// neighbours are the keys of the tasks just above and just below t in the one order among the
// tasks of t's status ("" at either end), read with task.list page by page.
func neighbours(r *web.Request, t domain.Task) (above, below string, err error) {
	core, caller := services.From(r).Core, frame.Caller(r)
	q := ops.TaskList{Query: domain.TaskQuery{Filter: domain.TaskFilter{Statuses: []domain.Status{t.Status}}}, Limit: ops.PageMax}
	found := false
	for {
		page, err := core.ListTasks(r.Context(), caller, q)
		if err != nil {
			return "", "", err
		}
		for _, x := range page.Tasks {
			switch {
			case found:
				return above, x.Key, nil
			case x.ID == t.ID:
				found = true
			default:
				above = x.Key
			}
		}
		if !page.More || len(page.Tasks) == 0 {
			return above, "", nil
		}
		after := page.Sort.PositionOf(page.Tasks[len(page.Tasks)-1])
		q.After = &after
	}
}
