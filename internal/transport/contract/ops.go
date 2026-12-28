package contract

import (
	"net/http"
	"slices"
	"sync"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// Operation is one catalogue operation's contract: its arguments by name, whichever surface
// carries them (a path, the query, the body or a tool's arguments), and its result.
type Operation struct {
	Name string
	args []member
	// Result is the REST answer, and MCP's unless Tool is set.
	Result *Schema
	// Tool is the MCP result where it differs: a write answers its task's TaskRef (05#6), meta_describe
	// a part (05#8), a list its rows without the REST page's nulls.
	Tool *Schema
	// Status is the REST answer's status; Upsert says a new row answers 201 and an existing one 200.
	Status int
	Upsert bool
	// Markdown says the REST answer may also be text/markdown, chosen by a parameter (04#8.1).
	Markdown bool
	// Raw says REST's body is the bytes themselves (04#9): the other arguments are query parameters.
	Raw bool
	// Bytes says REST answers the bytes themselves (04#9), whose schema Result is.
	Bytes bool
}

// versioned says the operation must carry expected_version (04#5): REST answers 428 without it.
func (o Operation) versioned() bool {
	for _, m := range o.args {
		if m.name == domain.FieldExpectedVersion && m.required {
			return true
		}
	}
	return false
}

// Args is the operation's arguments on a surface, as one object: on MCP a write adds the
// idempotency key, which REST takes as a header (05#5.3, 04#4).
func (o Operation) Args(surface domain.Surface) *Schema {
	members := make([]member, 0, len(o.args)+1)
	for _, m := range o.args {
		if m.only == "" || m.only == surface {
			members = append(members, m)
		}
	}
	if e, ok := ops.EntryNamed(o.Name); surface == domain.SurfaceMCP && ok && e.Kind == ops.KindWrite {
		members = append(members, req("idempotency_key", described(&Schema{Type: typeString, MinLength: new(1), MaxLength: new(200)},
			"Required on every write: a fresh key for each write, reused only to retry it (OP-4).")))
	}
	args := object("", members...)
	args.AdditionalProperties = &Schema{Not: &Schema{}} // a name not listed is refused (unknown_field)
	return args
}

// ToolResult is the operation's result on MCP.
func (o Operation) ToolResult() *Schema {
	if o.Tool != nil {
		return o.Tool
	}
	return o.Result
}

// Operations is the contract of every catalogue operation offered on REST or MCP, in the
// catalogue's order. A test fails when one has no row here, or a row no operation.
func Operations() []Operation {
	rows := built()
	out := make([]Operation, 0, len(rows))
	for _, e := range ops.Catalogue() {
		for _, o := range rows {
			if o.Name == e.Name {
				out = append(out, o.clone())
			}
		}
	}
	return out
}

// OperationNamed is one operation's contract with its schemas copied, so that the caller may set
// their fields; a list such as Required is still the contract's own.
func OperationNamed(name string) (Operation, bool) {
	o, ok := SharedOperation(name)
	return o.clone(), ok
}

// SharedOperation is one operation's contract without the copy, for a caller that only reads it:
// its schemas are the process's own, shared by every caller, and must never be changed. Each start
// registers every MCP tool, and copying their schemas was about half of that work (ERG-2373).
func SharedOperation(name string) (Operation, bool) {
	rows := built()
	i := slices.IndexFunc(rows, func(o Operation) bool { return o.Name == name })
	if i < 0 {
		return Operation{}, false
	}
	return rows[i], true
}

// built is every operation's contract, built once per process. Building it costs about 1.5 ms
// (tens of ms under -race), and each REST route and MCP tool looks one up, so every rest.New
// and mcp.New used to build it about a hundred times; the test suites start hundreds of
// servers, which pushed tests/feature and internal/harness past go test's 5 minutes on CI.
var built = sync.OnceValue(operations) //nolint:gochecknoglobals // built once per process and only read; callers get clones or promise only to read

// clone is a copy whose schemas the caller may change without touching built's.
func (o Operation) clone() Operation {
	o.args = slices.Clone(o.args)
	for i := range o.args {
		o.args[i].schema = o.args[i].schema.CloneSchemas()
	}
	o.Result = o.Result.CloneSchemas()
	o.Tool = o.Tool.CloneSchemas()
	return o
}

func page() []member {
	return []member{
		opt("limit", described(integer(), "How many, 1 to 200; 50 unless asked.")),
		opt("cursor", described(str(), "next_cursor of the page before.")),
	}
}

// tagNamesMembers are task.tag's and task.untag's arguments: the task, the names (REST's names,
// MCP's tags: 04#5, 05#7.1; decision W2-27c) and the reason.
func tagNamesMembers(about string) []member {
	names := described(listOf(str()), about)
	names.MinItems, names.MaxItems = new(1), new(domain.TagNamesMax)
	return []member{
		taskArg(),
		{name: "names", schema: names, required: true, only: domain.SurfaceAPI},
		{name: keyTags, schema: names, required: true, only: domain.SurfaceMCP},
		reason(),
	}
}

// taggedTool is task_tag's and task_untag's result (05#7.1): the task and its whole tag set after.
func taggedTool() *Schema {
	return object("The task and its tags after the call.",
		req("task", TaskRef()), req(keyTags, described(listOf(str()), "The task's whole tag set after the call, lower case and sorted.")))
}

// readyMembers are task.ready's arguments (T-02, T-03).
func readyMembers() []member {
	return []member{taskArg(), opt("reason", described(str(), "Why the task is ready now."))}
}

// decideApprovalMembers are task.decide_approval's arguments (AP-2).
func decideApprovalMembers() []member {
	return []member{
		taskArg(), req(domain.FieldExpectedVersion, described(integer(), "Review the current brief and send the task version shown to the owner.")), req("decision", described(oneOfWords(ops.DecisionApproved, ops.DecisionDeclined), "The owner's decision: approved moves the task on, declined sends it to inbox.")),
		opt("note", described(str(), "The owner's words, kept as the status note.")), opt("reason", described(str(), "The event's reason.")),
		opt("on_behalf_of", described(str(), "The owner's handle, when a relay records the owner's decision (A-3).")),
	}
}

// reviewOperations are review.accept and review.request_changes (T-18, T-19).
func reviewOperations() []Operation {
	task := func(about string) *Schema { return object(about, req("task", TaskRef())) }
	return []Operation{
		{Name: ops.OpReviewAccept, args: reviewMembers(false), Result: Task(), Tool: task("The task as done."), Status: http.StatusOK},
		{Name: ops.OpReviewRequestChanges, args: reviewMembers(true), Result: Task(), Tool: task("The task as ready again."), Status: http.StatusOK},
	}
}

// reviewMembers are review.accept's and review.request_changes's arguments (S-31).
func reviewMembers(noteRequired bool) []member {
	note := described(str(), "The reviewer's words, kept as the status note and the event's reason.")
	if noteRequired {
		note = described(str(), "What has to change: required. It becomes a decision comment the next attempt reads.")
	}
	n := opt("note", note)
	if noteRequired {
		n = req("note", note)
	}
	return []member{taskArg(), n, opt("reason", described(str(), "The event's reason; the note when left out.")), opt("on_behalf_of", described(str(), "The owner's handle, when a relay records the owner's review (A-3)."))}
}

// forceArg is force on a move that may take a held task from its holder (F-1, W4-08).
func forceArg() member {
	return opt("force", described(boolean(), "Take the task from the worker that holds it: its attempt ends as cancelled and its next call is refused attempt_ended (F-1)."))
}

// holdOperations are task.unready, task.block and task.unblock (T-04, T-20, T-21).
func holdOperations() []Operation {
	task := func(about string) *Schema { return object(about, req("task", TaskRef())) }
	why := func(about string) member { return opt("reason", described(str(), about)) }
	return []Operation{
		{Name: ops.OpTaskUnready, args: []member{taskArg(), why("Why the task is not ready after all."), forceArg()}, Result: Task(), Tool: task("The task, back in inbox."), Status: http.StatusOK},
		{Name: ops.OpTaskBlock, args: []member{
			taskArg(), req("reason", described(str(), "Why the task is stopped.")),
			opt("reason_code", described(oneOfWords(string(domain.ReasonManual), string(domain.ReasonNoResponse)), "manual (the default), or no_response for a silent worker.")),
			opt("blocked_on", described(str(), "What the task waits for, at most 500 characters.")), forceArg(),
		}, Result: Task(), Tool: task("The task as blocked."), Status: http.StatusOK},
		{Name: ops.OpTaskUnblock, args: []member{taskArg(), why("Why the task can go on.")}, Result: Task(), Tool: task("The task, to ready while the ready rule holds, else inbox."), Status: http.StatusOK},
	}
}

// viewListOp is view.list (07#8): the views in menu order.
func viewListOp() Operation {
	return Operation{Name: ops.OpViewList, Result: Items(View()), Status: http.StatusOK}
}

// viewSaveOp is view.save on REST (W6-03d): a new view without an id answers 201; with an id and
// the version read it replaces that view and answers 200.
func viewSaveOp() Operation {
	return Operation{Name: ops.OpViewSave, args: []member{
		opt("id", described(str(), "The view to replace; leave out to create one.")),
		opt("expected_version", described(integer(), "The version read; required with id, refused without it.")),
		req("name", described(str(), "One line; its slug is the view's address (/views/<slug>) and is unique.")),
		req("kind", oneOfWords("list", "board", "flow", "waiting", "workers")),
		req("query", described(str(), "The List's URL query without the leading ?, kept byte for byte.")),
		opt("hidden", boolean()), reason(),
	}, Result: View(), Status: http.StatusOK, Upsert: true}
}

func taskArg() member { return req("task", described(str(), "The task's id or key, such as ERG-12.")) }

func dropOp() Operation {
	return Operation{Name: ops.OpTaskDrop, args: []member{
		taskArg(), req("resolution", described(oneOfWords("wont_do", "duplicate", "superseded", "obsolete"), "How the task ends without being done.")),
		opt("other_task", described(str(), "Required for duplicate and superseded: the other task's id or key, which the drop links.")),
		req("reason", described(str(), "Why the task will not be worked.")), forceArg(),
		opt("cascade", described(boolean(), "Drop every open task below it too, all or none; refused task_held while one is held, force or not.")),
	}, Result: DropResult(), Tool: object("The task as dropped.", req("task", TaskRef()),
		opt("dropped_children", described(listOf(TaskRef()), "The tasks below it dropped with it, deepest first: only with cascade."))), Status: http.StatusOK}
}

func operations() []Operation {
	ok, created := http.StatusOK, http.StatusCreated
	return append([]Operation{
		{Name: ops.OpTaskCreate, args: taskCreateMembers(), Result: TaskCreated(), Tool: object("The new task.", req("task", TaskRef()), taskURL()), Status: created},
		{Name: ops.OpTaskUpdate, args: taskUpdateMembers(), Result: Task(), Tool: object("The task as changed.",
			req("task", TaskRef()), req("changed", described(listOf(str()), "The fields that changed, in table order; none when nothing did.")),
			req("approval_cleared", described(boolean(), "The change lapsed the task's approval; a ready task waits for the owner again (AP-3)."))), Status: ok},
		{Name: ops.OpTaskTag, args: tagNamesMembers("The names to add, 1 to 30: case and the spaces around a name do not matter."), Result: Task(), Tool: taggedTool(), Status: ok},
		{Name: ops.OpTaskUntag, args: tagNamesMembers("The names to take away, 1 to 30; a name the task does not hold changes nothing."), Result: Task(), Tool: taggedTool(), Status: ok},
		{Name: ops.OpTaskReady, args: readyMembers(), Result: Task(), Tool: object("The task as ready, or as needs_owner while its approval is pending.", req("task", TaskRef())), Status: ok},
		{Name: ops.OpTaskDecideApproval, args: decideApprovalMembers(), Result: Task(), Tool: object("The task after the decision.", req("task", TaskRef())), Status: ok},
		{Name: ops.OpTaskClose, args: []member{
			taskArg(), req("reason", described(str(), "Why the task is done without an attempt's result: a parent, or work finished outside Ergon.")), forceArg(),
		}, Result: Task(), Tool: object("The task as closed.", req("task", TaskRef())), Status: ok},
		{Name: ops.OpTaskReopen, args: []member{
			taskArg(), opt("ready", described(boolean(), "Go on to ready if the ready rule holds; inbox otherwise, and by default.")), opt("reason", described(str(), "Why the task is reopened.")),
		}, Result: Task(), Tool: object("The task as reopened.", req("task", TaskRef())), Status: ok},
		{Name: ops.OpTaskMove, args: taskMoveMembers(), Result: Task(), Tool: object("The task as placed.", req("task", TaskRef()),
			req("priority", described(enumOf("priority"), "The task's priority, which a move next to a task of another priority changes (OR-2)."))), Status: ok},
		dropOp(),
		{Name: ops.OpTaskGet, args: []member{
			taskArg(),
			{name: "include", only: domain.SurfaceAPI, schema: described(str(), "Lists to add to the task, comma separated: "+includeList()+" (the first 50 of each).")},
			{name: "include", only: domain.SurfaceMCP, schema: described(listOf(oneOfWords(transport.IncludeWords()...)), "Lists to add to the task: "+includeList()+" (the first 50 of each).")},
			opt("view", described(oneOfWords("full", "summary"),
				"full (the default): every field. summary: the key fields, the last 3 notes and the link, within 1,500 characters; no include.")),
		}, Result: TaskGot(), Tool: taskGotTool(), Status: ok},
		{Name: ops.OpTaskList, args: taskListMembers(), Result: Items(TaskRow()), Tool: TaskListPage(), Status: ok},
		{Name: ops.OpTaskHistory, args: append([]member{taskArg(), afterSeq()}, page()...), Result: EventPage(), Status: ok},
		{Name: ops.OpEventList, args: append([]member{
			afterSeq(), opt("task", described(str(), "Only this task's events, by id or key.")),
			opt("action", described(str(), "Only events of this operation, such as task.create.")),
			opt("entity", enumOf("entity")),
		}, page()...), Result: EventPage(), Status: ok},
		attachmentAddOp(),
		commentAddOp(),
		commentListOp(), attachmentListOp(), attachmentGetOp(), attachmentUploadOp(), attachmentDownloadOp(), attachmentUpdateOp(), attachmentRemoveOp(),
		{Name: ops.OpLinkAdd, args: []member{
			req("from", described(str(), "The task that depends on, duplicates, supersedes, follows up or relates to the other: its id or key.")),
			req("to", described(str(), "The other task: its id or key.")), req("kind", enumOf("link_kind")),
			opt("note", described(nullable(str()), "Why the link exists; one line.")), reason(),
		}, Result: Link(), Tool: object("The link and the from task.", req("link", LinkTool()), req("task", TaskRef())), Status: created},
		linkRemoveOp(),
		{Name: ops.OpActorSave, args: []member{
			req("actor", described(str(), "The actor's handle.")), req("display_name", str()), req("kind", enumOf("actor_kind")),
			opt("agent_kind", nullable(str())), req("capabilities", listOf(enumOf("capability"))), reason(),
		}, Result: Actor(), Status: ok, Upsert: true},
		{Name: ops.OpActorDisable, args: []member{req("actor", described(str(), "The actor's handle.")), reason()}, Result: Actor(), Status: ok},
		{Name: ops.OpActorList, Result: Items(Actor()), Status: ok},
		{Name: ops.OpActorMe, Result: Me(), Status: ok},
		{Name: ops.OpLaneSave, args: []member{
			req("lane", described(str(), "The lane's key.")), req("name", str()), opt("description", nullable(str())),
			opt("accepts_from", listOf(str())), opt("guarded", boolean()), opt("lease_seconds", nullable(leaseSeconds())),
			opt("position", nullable(integer())), reason(),
		}, Result: Lane(), Status: ok, Upsert: true},
		{Name: ops.OpLaneArchive, args: []member{req("lane", described(str(), "The lane's key.")), reason()}, Result: Lane(), Status: ok},
		{Name: ops.OpLaneList, args: []member{opt("include_archived", described(boolean(), "List archived lanes too."))}, Result: Items(Lane()), Status: ok},
		{Name: ops.OpTagUpdate, args: []member{
			req("tag", described(str(), "The tag's name.")), opt("description", nullable(str())), opt("color", nullable(str())), reason(),
		}, Result: Tag(), Status: ok},
		{Name: ops.OpTagList, args: page(), Result: Items(Tag()), Status: ok},
		{Name: ops.OpSettingSet, args: []member{
			req("key", described(str(), "The setting's key, as meta.describe lists it.")),
			req("value", described(anyJSON(), "A value of the setting's kind and within its rule.")), reason(),
		}, Result: Setting(), Status: ok},
		{Name: ops.OpMetaDescribe, args: []member{{
			name: "part", only: domain.SurfaceMCP,
			schema: described(oneOfWords("index", "enums", "fields", "limits", "settings", "rules", "tools"),
				"index (the default) lists the parts and their sizes; any other part is returned whole."),
		}}, Result: Meta(), Tool: MetaPart(), Status: ok},
		{Name: ops.OpCredentialIssue, args: []member{
			req("actor", described(str(), "The handle of the actor the token speaks for.")), req("name", str()),
			req("scopes", listOf(enumOf("capability"))), opt("expires_at", nullable(when())), reason(),
		}, Result: Credential(), Status: created},
		{Name: ops.OpCredentialList, Result: Items(Credential()), Status: ok},
		{Name: ops.OpCredentialRevoke, args: []member{req("credential", id()), reason()}, Result: Credential(), Status: ok},
	}, append(append(append(append(holdOperations(), deletionOperations()...), reviewOperations()...), batchOperation(), viewListOp(), viewSaveOp(), runReportOp(), runListOp(), flowSummaryOp(), commentEditOp(), taskSearchOp(), taskBundleOp(), redactOperation()), append(queueOperations(), questionOperations()...)...)...)
}

// attachmentAddMembers are attachment.add's arguments: the kind, the fields a kind needs and the
// optional ones (02#9). A form that does not fit its kind is refused with the form it expects.
// taskMoveMembers are task.move's arguments (04#6.1): exactly one of before, after, top and bottom,
// and the version read (OP-5).
func taskMoveMembers() []member {
	return []member{
		taskArg(),
		opt("before", described(str(), "Place the task just before this task (its id or key), taking its priority.")),
		opt("after", described(str(), "Place the task just after this task (its id or key), taking its priority.")),
		opt("top", described(enumOf("priority"), "Place the task first in this priority.")),
		opt("bottom", described(enumOf("priority"), "Place the task last in this priority.")),
		req(domain.FieldExpectedVersion, described(integer(), "The task's version as read; when it has moved on, nothing is written (OP-5, 04#5).")),
		reason(),
	}
}

func attachmentAddMembers() []member {
	line := func(doc string) *Schema { return nullable(described(str(), doc)) }
	return []member{
		taskArg(),
		req("kind", described(oneOfWords("link", "path", "commit", "pull_request", "knowledge"), "What it points at; a file goes to attachment.upload.")),
		opt("role", enumOf("attachment_role")),
		opt("title", line("A label for the reference.")),
		opt("description", line("Why it is attached and what to look at.")),
		opt("url", line("A web address with a scheme and a host: required for a link, or for a pull request with no repo and number.")),
		opt("repo", line("Required for a commit; for a pull request with no url.")),
		opt("path", line("Required for a path: a path inside repo, or on the machine where the work runs.")),
		opt("ref", line("Required for a commit: its hash, 7 to 64 hexadecimal digits; else a branch or tag.")),
		opt("locator", line("A place inside the target: a line range, a heading, a page.")),
		opt("external_system", line("Required for knowledge: the name of the knowledge base or tracker.")),
		opt("external_id", line("Required for knowledge, and for a pull request with no url (its number).")),
		reason(),
	}
}

// taskListMembers are task.list's arguments: REST's of 04#7.2 and 7.3, where a list's values are
// "any of", repeated or separated by commas; MCP's of 05#7, where they are a JSON list.
func taskListMembers() []member {
	anyOf := func(s *Schema, about string) *Schema {
		return described(s, about+" Any of: repeat it or separate values with commas.")
	}
	at := func(about string) *Schema { return described(when(), about) }
	both := func(name string, s *Schema, about string) []member {
		return []member{
			{name: name, schema: anyOf(s, about), only: domain.SurfaceAPI},
			{name: name, schema: described(listOf(s), about+" Any of them."), only: domain.SurfaceMCP},
		}
	}
	rest := func(m member) member { m.only = domain.SurfaceAPI; return m }
	tool := func(m member) member { m.only = domain.SurfaceMCP; return m }
	members := both("status", enumOf("status"), "These statuses.")
	members = append(members,
		opt("status_group", described(oneOfWords("backlog", "queued", "active", "waiting", "closed", "open"), "The statuses of these groups; open (the default) unless status names closed ones.")),
		rest(opt("include_closed", described(boolean(), "List closed tasks too; they are left out unless this or status names them."))))
	members = append(members, both("type", enumOf("task_type"), "These types.")...)
	members = append(members, both("priority", enumOf("priority"), "These priorities.")...)
	members = append(members, both("reasoning_effort", enumOf("reasoning_effort"), "With these reasoning efforts.")...)
	for _, m := range [][2]string{{fieldLane, "In these lanes, by key."}, {"project", "Of these projects."}, {"repo", "Of these repositories."}, {"area", "Of these areas."}, {"agent_kind", "For these agent kinds."}} {
		members = append(members, both(m[0], str(), m[1])...)
	}
	members = append(members,
		rest(opt("risk", anyOf(enumOf("risk"), "Of these risks."))), rest(opt("resolution", anyOf(enumOf("resolution"), "Closed with these resolutions."))),
		rest(opt("tag", described(str(), "Holds every tag named: repeat it for more."))), tool(opt(keyTags, described(listOf(str()), "Holds every one of these tags."))),
		rest(opt("any_tag", anyOf(str(), "Holds at least one of these tags."))),
		opt("parent", described(str(), "Children of this task, by id or key; none for tasks with no parent.")),
		rest(opt("deleted", described(oneOfWords("exclude", "include", "only"), "Soft-deleted tasks: left out (exclude, the default); include and only need admin."))),
		rest(opt("created_by", described(str(), "Filed by this actor, by handle."))), rest(opt("external_ref", described(str(), "This external reference, exactly."))),
		opt("created_after", at("Created later than this.")), opt("created_before", at("Created earlier than this.")),
		opt("updated_after", at("Changed later than this.")), rest(opt("closed_after", at("Closed later than this."))),
		opt("due_before", at("Due earlier than this.")),
	)
	members = append(members, both("attention", oneOfWords("slow", "stuck"), "With this attention as the read finds it (02#15).")...)
	members = append(members, both("flag", flagCode(), "With these problem flags as the read finds them (02#15).")...)
	members = append(members, both("holder", str(), "Whose open attempt these actors hold, by handle.")...)
	members = append(members, opt("waiting_on_owner", described(boolean(), "true: needs_owner, in_review or with an open question; false: the rest.")))
	members = append(members,
		rest(opt("view", described(oneOfWords("summary", "full"), "summary (the default) or full: every field, as task.get."))),
		rest(opt("sort", described(str(), "order (the default), created_at, updated_at, status_changed_at, due_at or number; - for descending; ties by number."))),
		tool(opt("order", described(oneOfWords("order", "updated_at", "created_at", "age_in_status", "due_at"), "The one order (the default) or a time; ties by number."))),
		tool(opt("direction", oneOfWords("asc", "desc"))),
		tool(opt("fields", described(listOf(str()), "More of the task's fields on each row, by name."))),
		opt("limit", described(integer(), "How many: REST 1 to 200, 50 unless asked; MCP 1 to 100, 20 unless asked.")),
		opt("cursor", described(str(), "next_cursor of the page before, with the same filters and order.")))
	return members
}

func afterSeq() member {
	return opt("after_seq", described(integer(), "Return the events after this seq."))
}

// commentAddOp is comment.add's contract (02#8, P-10): the kind (note when left out), the body,
// the comment it answers or corrects, and on_behalf_of for the owner's own words (relay).
func commentAddOp() Operation {
	return Operation{Name: ops.OpCommentAdd, args: []member{
		taskArg(), opt("kind", enumOf("comment_kind")),
		req("body", described(str(), "The words, never empty; at most 64 KB of Markdown.")),
		opt("reply_to", described(nullable(id()), "The comment this one answers or corrects: a comment on the same task.")),
		opt("on_behalf_of", nullable(described(str(), "The owner's handle, when the words are the owner's (relay, A-3)."))), reason(),
	}, Result: Comment(), Tool: object("The comment and the task it is on.", req("comment", Comment()), req("task", TaskRef())), Status: http.StatusCreated}
}

// attachmentAddOp is attachment.add's contract (02#9).
func attachmentAddOp() Operation {
	return Operation{Name: ops.OpAttachmentAdd, args: attachmentAddMembers(), Result: Attachment(), Tool: object("The attachment and the task it is on.",
		req("attachment", Attachment()), req("task", TaskRef())), Status: http.StatusCreated}
}

// commentEditOp is comment.edit's contract (CM-2, PH-10): the comment, its new body and the
// comment's version as read; on_behalf_of for the owner's own words (relay).
func commentEditOp() Operation {
	return Operation{Name: ops.OpCommentEdit, args: []member{
		req("comment", described(id(), "The comment's id.")),
		req("body", described(str(), "The new words of the comment, never empty; at most 64 KB of Markdown. The old words stay in the history.")),
		req(domain.FieldExpectedVersion, described(integer(), "The comment's version as read; when it has moved on, nothing is written (OP-5, 04#5).")),
		opt("reason", described(str(), "The event's reason.")),
		opt("on_behalf_of", described(str(), "The owner's handle, when a relay edits the owner's comment (A-3).")),
	}, Result: Comment(), Tool: object("The comment as edited and the task it is on.", req("comment", Comment()), req("task", TaskRef())), Status: http.StatusOK}
}

// commentListOp is comment.list's contract: the task, the kinds (REST's kind, any of; MCP's kinds,
// a list), the attempt, after, the order and a page.
func commentListOp() Operation {
	return Operation{Name: ops.OpCommentList, args: append([]member{
		taskArg(),
		{name: "kind", only: domain.SurfaceAPI, schema: described(str(), "Only comments of these kinds: any of note, decision, tried, failed, worked, learned, next; repeat it or separate values with commas.")},
		{name: "kinds", only: domain.SurfaceMCP, schema: described(listOf(enumOf("comment_kind")), "Only comments of these kinds.")},
		opt("attempt", described(id(), "Written by its actors while working this attempt of the task. A comment added before Ergon kept this has none.")),
		opt("after", described(when(), "Added later than this.")),
		opt("order", described(oneOfWords(ops.CommentOrderOldest, ops.CommentOrderNewest), "oldest first (the default) or newest first, by the time added.")),
	}, page()...), Result: Items(Comment()), Status: http.StatusOK, Tool: object("A page of comments, in the order asked for.",
		req("items", listOf(Comment())), opt("next_cursor", described(str(), "Present when more follow: pass it as cursor.")),
		opt("truncated", described(boolean(), "The page ended early to stay within 32 KB.")))}
}

// taskSearchOp is task.search's contract (04#7.6, P-04): q and task.list's filters but deleted, attention and flag, no
// order or page; hits as one-line rows (decision W3-06c).
func taskSearchOp() Operation {
	args := []member{req("q", described(&Schema{Type: typeString, MinLength: new(domain.SearchPhraseMin), MaxLength: new(domain.SearchPhraseMax)},
		"The words to look for, 2 to 200 characters: all in the task's own text, or all in one comment."))}
	tool := []string{"status", "status_group", fieldLane, "project", keyTags, "created_after"} // P-04 criterion 3; the tool list stays small
	for _, m := range taskListMembers() {
		switch {
		case slices.Contains([]string{"deleted", "view", "sort", "order", "direction", "fields", "cursor", "limit", "attention", "flag"}, m.name):
		case m.only != domain.SurfaceAPI && slices.Contains(tool, m.name):
			args = append(args, m)
		case m.only != domain.SurfaceMCP:
			m.only = domain.SurfaceAPI
			args = append(args, m)
		}
	}
	args = append(args, opt("limit", described(integer(), "How many hits, 1 to 25; 10 unless asked. Without it the hits stay under 4,000 characters.")))
	row := object("One hit as one line: best first.",
		req("key", str()), req("title", str()), req("status", enumOf("status")), opt("project", str()), opt(fieldLane, str()),
		req("updated_at", when()), req("score", described(number(), "Relevance: higher is better.")),
		req("matched_field", described(oneOfWords(domain.MatchTitle, domain.MatchOwnerWords, domain.MatchDescription, domain.MatchContract, domain.MatchComments),
			"The first place holding a word of q.")),
		req("snippet", described(str(), "Up to 200 characters of that place, on one line.")),
		req("attention", described(Attention(), "The task's attention as read (02#15).")))
	return Operation{Name: ops.OpTaskSearch, args: args, Status: http.StatusOK, Result: object("The hits, best first; an empty list when none match.",
		req("items", listOf(row)), req("truncated", described(boolean(), "Hits were left out to stay under 4,000 characters: name a limit for more.")))}
}

// attachmentListOp is attachment.list's contract: the task, a kind and a role, removed ones too
// when asked, and a page.
func attachmentListOp() Operation {
	return Operation{Name: ops.OpAttachmentList, args: append([]member{
		taskArg(), opt("kind", enumOf("attachment_kind")), opt("role", enumOf("attachment_role")),
		opt("include_removed", described(boolean(), "Removed attachments too; false unless asked.")),
	}, page()...), Result: Items(Attachment()), Status: http.StatusOK, Tool: object("A page of attachments, oldest first.",
		req("items", listOf(Attachment())), opt("next_cursor", described(str(), "Present when more follow: pass it as cursor.")),
		opt("truncated", described(boolean(), "The page ended early to stay within 32 KB.")))}
}

// attachmentUploadOp is attachment.upload's contract: REST's body is the file (04#9), MCP's the
// text or base64 of a small one (05#10.1). A file the task holds already answers 200.
func attachmentUploadOp() Operation {
	return Operation{Name: ops.OpAttachmentUpload, Raw: true, args: []member{
		taskArg(), req("file_name", described(str(), "The file's name, one line.")),
		{name: "text", only: domain.SurfaceMCP, schema: described(str(), "The file as UTF-8 text, at most 256 KB; or content_base64.")},
		{name: "content_base64", only: domain.SurfaceMCP, schema: described(str(), "The bytes in base64, at most 1 MB decoded; a larger file goes to REST's upload (25 MB).")},
		opt("role", enumOf("attachment_role")), opt("title", str()), opt("description", str()), reason(),
	}, Result: Attachment(), Tool: object("The file, its task, and whether the task held it already.",
		req("attachment", Attachment()), req("task", TaskRef()), req("deduplicated", boolean())), Status: http.StatusOK, Upsert: true}
}

// attachmentDownloadOp is attachment.download's contract: REST answers the bytes (04#9); MCP a
// text file's slice, or a small file's fields beside its bytes as an embedded resource (05#10.2).
func attachmentDownloadOp() Operation {
	return Operation{Name: ops.OpAttachmentDownload, Bytes: true, args: []member{
		attachmentArg(),
		{name: "offset", only: domain.SurfaceMCP, schema: described(integer(), "A text file's first byte to read; 0 when left out.")},
		{name: "length", only: domain.SurfaceMCP, schema: described(integer(), "How many bytes of a text file to read: at most 256 KB, the default.")},
	}, Result: &Schema{Type: typeString, Format: "binary", Description: "The file's bytes."}, Status: http.StatusOK, Tool: object(
		"A text file's slice; for other bytes, the file's fields beside an embedded resource that holds them.",
		req("attachment", Attachment()), req("offset", integer()), req("length", described(integer(), "How many bytes were read.")),
		req("total_bytes", integer()), opt("text", described(str(), "The bytes read, for a text file.")))}
}

// attachmentUpdateOp is attachment.update's contract: the fields given change, null clears a title
// or description; MCP answers the attachment and its task.
func attachmentUpdateOp() Operation {
	return Operation{Name: ops.OpAttachmentUpdate, args: []member{
		attachmentArg(), opt("title", nullable(str())), opt("description", nullable(str())), opt("role", enumOf("attachment_role")), reason(),
	}, Result: Attachment(), Tool: object("The attachment and the task it is on.", req("attachment", Attachment()), req("task", TaskRef())), Status: http.StatusOK}
}

// attachmentRemoveOp is attachment.remove's contract: the attachment, hidden; MCP answers it and
// its task.
func attachmentRemoveOp() Operation {
	return Operation{
		Name: ops.OpAttachmentRemove, args: []member{attachmentArg(), reason()}, Result: Attachment(),
		Tool: object("The attachment and the task it is on.", req("attachment", Attachment()), req("task", TaskRef())), Status: http.StatusOK,
	}
}

// attachmentGetOp is attachment.get's contract: one attachment's fields, never its bytes.
func attachmentGetOp() Operation {
	return Operation{Name: ops.OpAttachmentGet, args: []member{attachmentArg()}, Result: Attachment(), Status: http.StatusOK}
}

func attachmentArg() member { return req("attachment", described(id(), "The attachment's id.")) }

// linkRemoveOp is link.remove's contract: the link and the reason (LK-4).
func linkRemoveOp() Operation {
	return Operation{
		Name: ops.OpLinkRemove, args: []member{req("link", described(id(), "The link's id.")), reason()}, Result: Link(),
		Tool: object("The from task.", req("task", TaskRef())), Status: http.StatusOK,
	}
}
