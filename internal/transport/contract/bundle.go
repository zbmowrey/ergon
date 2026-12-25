package contract

import (
	"net/http"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// taskBundleOp is task.bundle's contract (04#8, 05#9.3): the task, the budget and the format. On
// REST format=brief answers text/markdown (Markdown); on MCP its result is {key, brief, truncated}
// with the Markdown as the text block (FX-23).
func taskBundleOp() Operation {
	return Operation{Name: ops.OpTaskBundle, args: []member{
		taskArg(),
		{name: "max_bytes", only: domain.SurfaceAPI, schema: described(integer(), "Budget in bytes, 16384-2097152 (default 262144); over it, parts are cut in a fixed order.")},
		{name: "max_bytes", only: domain.SurfaceMCP, schema: described(integer(), "Budget in bytes, 16384-204800 (default 65536).")},
		opt("format", described(oneOfWords("json", "brief"), "brief: as Conductor's Markdown brief.")),
	}, Result: Bundle(), Tool: BundleTool(), Status: http.StatusOK, Markdown: true}
}

// Bundle is the context bundle (04#8): its sections in the order of 02#16.3, a field or section
// with no value left out, and the cuts.
func Bundle() *Schema {
	task := withFlags(Task())
	task.Description = "The task: every field that has a value, its flags and attention."
	comment := Comment()
	comment.Properties["author_handle"] = described(str(), "The author's handle.")
	comment.PropertyOrder, comment.Required = append(comment.PropertyOrder, "author_handle"), append(comment.Required, "author_handle")
	attachment := Attachment()
	attachment.Properties["text"] = described(str(), "A text file's text, at most 32 KB, unless cut.")
	attachment.PropertyOrder = append(attachment.PropertyOrder, "text")
	question := Question() // a question with no options leaves them out (04#8)
	question.Required = slices.DeleteFunc(question.Required, func(name string) bool { return name == "options" })
	return bundleOf(task, comment, attachment, question)
}

// earlierAttempt is an ended attempt as the bundle shows it (04#8): how it ended and its result.
func earlierAttempt() *Schema {
	return object("", req("number", integer()), req("outcome", enumOf("attempt_outcome")), opt("summary", str()),
		opt("changed", listOf(&Schema{Type: typeObject})), opt("commits", listOf(&Schema{Type: typeObject})),
		opt("verified", str()), opt("findings", listOf(str())), opt("next", str()), opt("end_note", str()),
		opt("ended_by", described(str(), "The handle of who ended it.")), req("ended_at", when()))
}

// BundleTool is task_bundle's result: the bundle, or with format brief {key, brief, truncated}. Its
// rows are objects named by their members, not listed field by field, so the tool list stays
// within its budget (05#9.1, decision W3-04d).
func BundleTool() *Schema {
	rows := func(doc string) *Schema { return listOf(described(&Schema{Type: typeObject}, doc)) }
	return object("The bundle (no nulls, no empty sections); with format brief only key, brief and truncated.",
		opt("task", described(&Schema{Type: typeObject}, "task_get's fields that have a value.")),
		opt("parents", rows("key, title, goal; nearest first.")), opt("dependencies", rows("key, title, status.")),
		opt("links", rows("key, title, status, kind, direction (out or in).")),
		opt("earlier_attempts", rows("number, outcome, ended_at, ended_by, end_note and the result; newest first.")),
		opt("comments", rows("comment_list's row and author_handle; oldest first.")),
		opt("attachments", rows("Role context; text of a small text file.")),
		opt("questions", rows("key, body, state, options, answer; open first.")),
		opt("available_operations", listOf(str())),
		opt("truncated", rows("section, omitted, fetch: in cut order.")),
		opt("key", str()), opt("brief", described(str(), "The Markdown, also the text block.")))
}

func bundleOf(task, comment, attachment, question *Schema) *Schema {
	related := func(more ...member) *Schema {
		return object("", append([]member{req("key", str()), req("title", str()), req("status", enumOf("status"))}, more...)...)
	}
	cut := object("", req("section", oneOfWords("attachments", "comments", "earlier_attempts", "links")), req("omitted", str()),
		req("fetch", described(str(), "The route or tool call that returns the rest.")))
	return object("Everything needed to do a task, in one read (02#16.3); no nulls, no empty sections.",
		req("task", task),
		opt("parents", described(listOf(object("", req("key", str()), req("title", str()), opt("goal", str()))), "Nearest first.")),
		opt("dependencies", described(listOf(related()), "The tasks it depends on.")),
		opt("links", described(listOf(related(req("kind", enumOf("link_kind")),
			req("direction", described(oneOfWords("out", "in"), "in: the other task links to this one.")))), "Other links.")),
		opt("earlier_attempts", described(listOf(earlierAttempt()), "Ended attempts with their results, newest first.")),
		opt("comments", described(listOf(comment), "Oldest first.")),
		opt("attachments", described(listOf(attachment), "Role context, not removed.")),
		opt("questions", described(listOf(question), "With their answers, open ones first.")),
		opt("available_operations", described(listOf(str()), "What the caller may call on the task now, by its state.")),
		opt("truncated", described(listOf(cut), "What was cut to keep within max_bytes, in cut order.")))
}
