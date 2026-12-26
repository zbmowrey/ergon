// Package contract declares the API's contract once (PL-7, AR-15): each catalogue operation's
// arguments and result as JSON Schema, built from the domain's tables (the task's fields, the
// enums) and one schema per wire row of transport. The MCP tool schemas and openapi.yaml are both
// generated from it, and TS-5 holds every answer of both surfaces to it.
package contract

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// Schema is a JSON Schema (2020-12): the dialect OpenAPI 3.1 and MCP share.
type Schema = jsonschema.Schema

const (
	typeString  = "string"
	typeInteger = "integer"
	typeObject  = "object"
	typeArray   = "array"
	typeNull    = "null"
)

func str() *Schema     { return &Schema{Type: typeString} }
func id() *Schema      { return &Schema{Type: typeString, Format: "uuid"} }
func when() *Schema    { return &Schema{Type: typeString, Format: "date-time"} }
func integer() *Schema { return &Schema{Type: typeInteger} }
func boolean() *Schema { return &Schema{Type: "boolean"} }

// leaseSeconds is a lane's own lease length (02#6), within its bounds.
func leaseSeconds() *Schema {
	s := integer()
	s.Minimum, s.Maximum = new(1.0), new(float64(domain.LeaseSecondsMax))
	return s
}

func listOf(items *Schema) *Schema { return &Schema{Type: typeArray, Items: items} }

func described(s *Schema, doc string) *Schema { s.Description = doc; return s }

// enumOf is a string of one of the domain's enums (02#5), by the enum's name. Unknown names are a
// programming error: the tables are the domain's.
func enumOf(name string) *Schema {
	for _, e := range domain.Enums() {
		if e.Name == name {
			s := str()
			for _, v := range e.Values {
				s.Enum = append(s.Enum, v)
			}
			return s
		}
	}
	panic("contract: no enum named " + name)
}

// nullable is s that may also be null (an enum lists null among its values, or null would fail it).
func nullable(s *Schema) *Schema {
	c := s.CloneSchemas()
	if c.Type != "" {
		c.Types, c.Type = []string{c.Type, typeNull}, ""
	}
	if c.Enum != nil {
		c.Enum = append(c.Enum, nil)
	}
	return c
}

// member is one property of an object: its schema, whether it must be present, and the one
// surface it belongs to when it is not both ("" for both).
type member struct {
	name     string
	schema   *Schema
	required bool
	only     domain.Surface
}

// opt is a member that may be absent.
func opt(name string, s *Schema) member { return member{name: name, schema: s} }

// object is an object of the members, in their order.
func object(doc string, members ...member) *Schema {
	o := &Schema{Type: typeObject, Description: doc, Properties: map[string]*Schema{}}
	for _, m := range members {
		o.Properties[m.name] = m.schema
		o.PropertyOrder = append(o.PropertyOrder, m.name)
		if m.required {
			o.Required = append(o.Required, m.name)
		}
	}
	return o
}

// fieldSchema is one field of the task's table (P2-j) as JSON Schema: its kind, its enum, its
// bounds. A size in bytes has no JSON Schema keyword, so it is said in the description.
func fieldSchema(f domain.Field) *Schema {
	s := kindSchema(f)
	switch {
	case f.Max == 0:
	case f.Kind == domain.KindInt:
		s.Maximum = new(float64(f.Max))
	case f.Kind == domain.KindText:
		s.MaxLength = new(int(f.Max))
	case f.Kind == domain.KindTextSet:
		s.MaxItems = new(int(f.Max))
	case f.Kind == domain.KindMarkdown, f.Kind == domain.KindJSON:
		s.Description = "At most " + strconv.FormatInt(f.Max, 10) + " bytes."
	}
	if f.Kind == domain.KindInt && f.Min != 0 {
		s.Minimum = new(float64(f.Min))
	}
	if f.Null != domain.NullNever {
		s = nullable(s)
	}
	return s
}

// kindSchema is the JSON type of a field's kind (02#1).
func kindSchema(f domain.Field) *Schema {
	switch f.Kind {
	case domain.KindUUID:
		return id()
	case domain.KindRef:
		if f.Of == fieldLane { // a lane is named by its key (02#6)
			return str()
		}
		return id()
	case domain.KindInt:
		return integer()
	case domain.KindBool:
		return boolean()
	case domain.KindTime:
		return when()
	case domain.KindEnum:
		return enumOf(f.Of)
	case domain.KindTextSet:
		s := listOf(&Schema{Type: typeString, MaxLength: new(domain.TagMax)})
		s.UniqueItems = true
		return s
	case domain.KindJSON:
		return &Schema{Type: typeObject}
	case domain.KindText, domain.KindMarkdown:
	}
	return str()
}

// Task is a task on the wire: every field of the table by name (02#4). A field that may be null
// is sent as null on REST and left out on MCP.
func Task() *Schema {
	members := make([]member, 0, len(domain.TaskFields()))
	for _, f := range domain.TaskFields() {
		s := fieldSchema(f)
		if f.Name == "expected_minutes" { // one stored before the bound is shown as it is (ERG-2321)
			s.Maximum = nil
		}
		members = append(members, member{name: f.Name, schema: s, required: f.Null == domain.NullNever})
	}
	return object("A task: every field of the domain model's section 4 by name.", members...)
}

// Link is a link between two tasks on REST (02#7): both tasks by key and by id.
func Link() *Schema {
	return object("A link between two tasks (02#7): from depends on, duplicates, supersedes, follows up or relates to to.",
		req("id", id()), req("from_task", described(str(), "The from task's key.")), req("to_task", described(str(), "The to task's key.")),
		req("from_task_id", id()), req("to_task_id", id()), req("kind", enumOf("link_kind")),
		req("note", described(nullable(str()), "Why the link exists.")), req("created_by", described(id(), "The actor who made it.")),
		req("created_at", when()))
}

// LinkTool is a link on MCP (05#6): its id, kind, both tasks by key, title and status, and the note.
func LinkTool() *Schema {
	end := func(about string) *Schema {
		return described(object("", req("key", str()), req("title", str()), req("status", enumOf("status"))), about)
	}
	return object("A link between two tasks (02#7).", req("id", id()), req("kind", enumOf("link_kind")),
		req("from", end("The from task.")), req("to", end("The to task.")), opt("note", described(str(), "Why the link exists.")))
}

// withFlags is s with the derived flags and attention of a task read (02#15, P6-a).
func withFlags(s *Schema) *Schema {
	flag := object("A problem flag (02#15), computed at read from recorded data.", req("code", flagCode()),
		req("level", oneOfWords("slow", "stuck")), req("since", described(when(), "When it began to hold.")),
		req("message", described(str(), "The reason in words, such as \"no heartbeat for 14 min\".")))
	s.Properties["flags"] = described(listOf(flag), "The task's flags at the clock, stuck ones first.")
	s.Properties["attention"] = described(Attention(), "stuck if any flag is, else slow if any is, else none.")
	s.PropertyOrder = append(s.PropertyOrder, "flags", "attention")
	return s
}

// flagCode is the code of a problem flag (02#15).
func flagCode() *Schema {
	var codes []string
	for _, c := range domain.FlagCodes() {
		codes = append(codes, string(c))
	}
	return oneOfWords(codes...)
}

// Attention is a task's attention (02#15).
func Attention() *Schema { return oneOfWords("none", "slow", "stuck") }

// TaskRow is a task in a list (04#7.3): the summary view's fields always, every field with view=full.
func TaskRow() *Schema {
	row := withFlags(Task())
	row.Description = "A task in a list: the summary view's fields, or every field with view=full."
	summary := domain.SummaryFields()
	row.Required = slices.DeleteFunc(row.Required, func(name string) bool { return !slices.Contains(summary, name) })
	return row
}

// includeList names task.get's include words in a description.
func includeList() string { return strings.Join(transport.IncludeWords(), ", ") }

// TaskGot is task.get's answer: the task, and the lists asked for with include beside its fields.
func TaskGot() *Schema {
	s := withFlags(Task().CloneSchemas())
	s.Description = "A task: every field and include's lists (view=full, the default), or the summary view (view=summary)."
	view := domain.SummaryViewFields()
	s.Required = slices.DeleteFunc(s.Required, func(name string) bool { return !slices.Contains(view, name) })
	note := object("A comment, its body cut to 200 characters.", req("kind", enumOf("comment_kind")), req("author", id()), req("created_at", when()), req("body", str()))
	s.Properties["notes"] = described(listOf(note), "The last 3 comments, oldest first: only with view=summary.")
	s.Properties["url"] = described(str(), "The link to the task's detail pane: only with view=summary.")
	s.Properties["truncated"] = described(boolean(), "A text was cut and ends with …: only with view=summary.")
	s.Properties["available_operations"] = described(listOf(str()), "What the caller may call on the task now, by its state: not with view=summary.")
	s.Properties["comments"] = described(listOf(Comment()), "The task's comments, oldest first, first 50: only with include=comments.")
	s.Properties["comments_next_cursor"] = described(str(), "More comments follow: comment.list's cursor.")
	s.Properties["attachments"] = described(listOf(Attachment()), "The task's attachments, first 50: only with include=attachments.")
	s.Properties["links"] = described(listOf(Link()), "The task's links from either end, first 50: only with include=links.")
	s.Properties["children"] = described(listOf(TaskRow()), "The task's children with their status, first 50: only with include=children.")
	s.Properties["questions"] = described(listOf(Question()), "The task's questions with their answers, first 50: only with include=questions.")
	counts := object("A parent's children by status group, derived (PC-5).",
		req("total", integer()), req("open", integer()), req("done", integer()), req("dropped", integer()))
	s.Properties["child_counts"] = described(counts, "Only on a parent: how many children are done out of how many.")
	s.Properties["closable"] = described(boolean(), "Only on a parent: it has children and none is open.")
	s.PropertyOrder = append(s.PropertyOrder, "available_operations", "comments", "comments_next_cursor", "attachments", "links", "questions", "children", "child_counts", "closable", "notes", "url", "truncated")
	return s
}

// taskGotTool is task_get's output schema: TaskGot with each question an object question_list
// describes, which keeps a read token's tools/list within its budget (05#9.1, as W3-04d).
func taskGotTool() *Schema {
	s := TaskGot()
	s.Properties["questions"].Items = &Schema{Type: typeObject, Description: "As a row of question_list."}
	return s
}

// fieldLane is the lane's field and argument.
const fieldLane = "lane"

// RowFields are task_list's row (05#6 TaskRow) as far as phase 2 holds it; fields adds more.
func RowFields() []string {
	return []string{"id", "key", "status", "version", "last_event_seq", "title", "type", "priority", fieldLane, "parent_id", "due_at", "attention"}
}

// TaskListPage is task_list's answer: its rows, next_cursor, and truncated when the page ended early
// to stay within 32 KB (05#9).
func TaskListPage() *Schema {
	row := withFlags(Task())
	row.Description = "A task's row: TaskRow, and the fields asked for."
	row.Required = slices.DeleteFunc(row.Required, func(name string) bool { return !slices.Contains(RowFields(), name) })
	return object("A page of tasks.", req("items", listOf(row)), opt("next_cursor", str()),
		opt("truncated", described(boolean(), "The page ended early to stay within 32 KB; next_cursor goes on.")))
}

// TaskCreate is task.create's arguments: the fields a Producer writes, null clearing one (OP-6),
// and the reason. A field with no default that may not be null must be given (title).
func TaskCreate() *Schema {
	return object("The new task's fields by name, and the reason for its event.", taskCreateMembers()...)
}

func taskCreateMembers() []member {
	members := make([]member, 0, len(domain.TaskFields())+1)
	for _, f := range domain.TaskFields() {
		if !f.WritableBy(domain.WriterProducer) || f.Meta {
			continue
		}
		s := fieldSchema(f)
		if f.Default != nil {
			s.Default = mustJSON(f.Default)
		}
		members = append(members, member{name: f.Name, schema: s, required: f.Null == domain.NullNever && f.Default == nil})
	}
	inherit := described(listOf(oneOfWords(ops.InheritGroups()...)),
		"With parent_id: parent's fields to copy once where unset (PC-6): classification (project, repo, area), tags, lane, contract.")
	return append(members, opt("inherit", inherit), reason())
}

// DropResult is task.drop's REST answer: the task, and what a cascade dropped with it.
func DropResult() *Schema {
	s := Task().CloneSchemas()
	s.Description = "The task as dropped: every field of the domain model's section 4 by name, and cascaded."
	s.Properties["cascaded"] = described(listOf(str()), "The keys of the tasks below it dropped with it, deepest first: only with cascade.")
	return s
}

// TaskCreated is task.create's REST answer: the task and the link to its detail pane (P-01).
func TaskCreated() *Schema {
	s := Task().CloneSchemas()
	s.Description = "The new task: every field of the domain model's section 4 by name, and url."
	s.Properties["url"] = taskURL().schema
	s.Required = append(s.Required, "url")
	return s
}

func taskURL() member {
	return req("url", described(str(), "The task's detail pane on the dashboard (APP_URL/t/<key>)."))
}

// taskUpdateMembers are task.update's arguments: the task, any field the Producer writes (null
// clears one the field table lets be null, OP-6), the version read (OP-5) and relay (A-3).
func taskUpdateMembers() []member {
	members := []member{req("task", described(str(), "The task's id or key, such as ERG-12."))}
	for _, f := range domain.TaskFields() {
		if f.WritableBy(domain.WriterProducer) && !f.Meta {
			members = append(members, opt(f.Name, fieldSchema(f)))
		}
	}
	return append(members,
		req(domain.FieldExpectedVersion, described(integer(), "The task's version as read; when it has moved on, nothing is written (OP-5, 04#5).")),
		opt("on_behalf_of", nullable(described(str(), "The owner's handle, to speak for the owner with relay (A-3)."))),
		reason())
}

// reason is the event's why (OP-7), which every write takes.
func reason() member {
	return opt("reason", nullable(described(str(), "Why: recorded on the event (OP-7).")))
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic("contract: a default of the field table has no JSON form") // the table holds strings, lists and objects
	}
	return b
}
