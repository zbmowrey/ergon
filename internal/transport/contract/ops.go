package contract

import (
	"net/http"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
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
		members = append(members, opt("idempotency_key", described(&Schema{Type: typeString, MaxLength: new(200)},
			"A fresh key for each write, reused only to retry it (OP-4).")))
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
	rows := operations()
	out := make([]Operation, 0, len(rows))
	for _, e := range ops.Catalogue() {
		for _, o := range rows {
			if o.Name == e.Name {
				out = append(out, o)
			}
		}
	}
	return out
}

// OperationNamed is one operation's contract.
func OperationNamed(name string) (Operation, bool) {
	i := slices.IndexFunc(operations(), func(o Operation) bool { return o.Name == name })
	if i < 0 {
		return Operation{}, false
	}
	return operations()[i], true
}

func page() []member {
	return []member{
		opt("limit", described(integer(), "How many, 1 to 200; 50 unless asked.")),
		opt("cursor", described(str(), "next_cursor of the page before.")),
	}
}

func taskArg() member { return req("task", described(str(), "The task's id or key, such as ERG-12.")) }

func operations() []Operation {
	ok, created := http.StatusOK, http.StatusCreated
	return []Operation{
		{Name: ops.OpTaskCreate, args: taskCreateMembers(), Result: TaskCreated(), Tool: object("The new task.", req("task", TaskRef()), taskURL()), Status: created},
		{Name: ops.OpTaskUpdate, args: taskUpdateMembers(), Result: Task(), Tool: object("The task as changed.",
			req("task", TaskRef()), req("changed", described(listOf(str()), "The fields that changed, in table order; none when nothing did."))), Status: ok},
		{Name: ops.OpTaskGet, args: []member{
			taskArg(),
			{name: "include", only: domain.SurfaceAPI, schema: described(str(), "Lists to add to the task, comma separated: attachments (the first 50).")},
			{name: "include", only: domain.SurfaceMCP, schema: described(listOf(oneOfWords("attachments")), "Lists to add to the task: attachments (the first 50).")},
		}, Result: TaskGot(), Status: ok},
		{Name: ops.OpTaskList, args: taskListMembers(), Result: Items(TaskRow()), Status: ok},
		{Name: ops.OpTaskHistory, args: append([]member{taskArg(), afterSeq()}, page()...), Result: EventPage(), Status: ok},
		{Name: ops.OpEventList, args: append([]member{
			afterSeq(), opt("task", described(str(), "Only this task's events, by id or key.")),
			opt("action", described(str(), "Only events of this operation, such as task.create.")),
			opt("entity", enumOf("entity")),
		}, page()...), Result: EventPage(), Status: ok},
		{Name: ops.OpAttachmentAdd, args: attachmentAddMembers(), Result: Attachment(), Tool: object("The attachment and the task it is on.",
			req("attachment", Attachment()), req("task", TaskRef())), Status: created},
		{Name: ops.OpActorSave, args: []member{
			req("actor", described(str(), "The actor's handle.")), req("display_name", str()), req("kind", enumOf("actor_kind")),
			opt("agent_kind", nullable(str())), req("capabilities", listOf(enumOf("capability"))), reason(),
		}, Result: Actor(), Status: ok, Upsert: true},
		{Name: ops.OpActorDisable, args: []member{req("actor", described(str(), "The actor's handle.")), reason()}, Result: Actor(), Status: ok},
		{Name: ops.OpActorList, Result: Items(Actor()), Status: ok},
		{Name: ops.OpActorMe, Result: Me(), Status: ok},
		{Name: ops.OpLaneSave, args: []member{
			req("lane", described(str(), "The lane's key.")), req("name", str()), opt("description", nullable(str())),
			opt("accepts_from", listOf(str())), opt("guarded", boolean()), opt("lease_seconds", nullable(integer())),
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
	}
}

// attachmentAddMembers are attachment.add's arguments: the kind, the fields a kind needs and the
// optional ones (02#9). A form that does not fit its kind is refused with the form it expects.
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

// taskListMembers are task.list's arguments (04#7.2, 7.3); a list's values are "any of", repeated or
// separated by commas.
func taskListMembers() []member {
	anyOf := func(s *Schema, about string) *Schema {
		return described(s, about+" Any of: repeat it or separate values with commas.")
	}
	at := func(about string) *Schema { return described(when(), about) }
	return append([]member{
		opt("status", anyOf(enumOf("status"), "These statuses.")),
		opt("status_group", anyOf(oneOfWords("backlog", "queued", "active", "waiting", "closed", "open"), "The statuses of these groups.")),
		opt("include_closed", described(boolean(), "List closed tasks too; they are left out unless this or status names them.")),
		opt("type", anyOf(enumOf("task_type"), "These types.")), opt("priority", anyOf(enumOf("priority"), "These priorities.")),
		opt("lane", anyOf(str(), "In these lanes, by key.")), opt("project", anyOf(str(), "Of these projects.")),
		opt("repo", anyOf(str(), "Of these repositories.")), opt("area", anyOf(str(), "Of these areas.")),
		opt("risk", anyOf(enumOf("risk"), "Of these risks.")), opt("resolution", anyOf(enumOf("resolution"), "Closed with these resolutions.")),
		opt("tag", described(str(), "Holds every tag named: repeat it for more.")), opt("any_tag", anyOf(str(), "Holds at least one of these tags.")),
		opt("parent", described(str(), "Children of this task, by id or key; none for tasks with no parent.")),
		opt("deleted", described(oneOfWords("exclude", "include", "only"), "Soft-deleted tasks: left out (exclude, the default); include and only need admin.")),
		opt("created_by", described(str(), "Filed by this actor, by handle.")), opt("external_ref", described(str(), "This external reference, exactly.")),
		opt("created_after", at("Created later than this.")), opt("created_before", at("Created earlier than this.")),
		opt("updated_after", at("Changed later than this.")), opt("closed_after", at("Closed later than this.")),
		opt("due_before", at("Due earlier than this.")),
		opt("view", described(oneOfWords("summary", "full"), "summary (the default) or full: every field, as task.get.")),
		opt("sort", described(str(), "order (the default), created_at, updated_at, status_changed_at, due_at or number; - for descending; ties by number.")),
	}, page()...)
}

func afterSeq() member {
	return opt("after_seq", described(integer(), "Return the events after this seq."))
}
