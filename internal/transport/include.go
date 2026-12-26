package transport

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Includable are the lists task.get can add (04#7.4); built are the ones whose rows exist so far.
var (
	includable = []string{"comments", "attachments", "links", "attempts", "questions", "children"}                                  //nolint:gochecknoglobals // a read-only list of names
	built      = []string{ops.IncludeComments, ops.IncludeAttachments, ops.IncludeLinks, ops.IncludeChildren, ops.IncludeQuestions} //nolint:gochecknoglobals // a read-only list of names
)

// IncludeWords are the words task.get's include takes: the schema and descriptions come from them.
func IncludeWords() []string { return slices.Clone(built) }

// ParseInclude reads task.get's include: names, or on REST one value of names with commas. It
// returns the lists to add and, when a name is not one of the six or not built yet, what is wrong
// (a 400 invalid_parameter on REST, a refused argument on MCP).
func ParseInclude(names []string) ([]string, string) {
	var out []string
	for _, n := range names {
		for name := range strings.SplitSeq(n, ",") {
			switch {
			case name == "":
			case slices.Contains(built, name):
				if !slices.Contains(out, name) {
					out = append(out, name)
				}
			case slices.Contains(includable, name):
				return nil, name + " is not included yet; include takes " + strings.Join(built, ", ") + "."
			default:
				return nil, name + " is not a list task.get includes; include takes " + strings.Join(includable, ", ") + "."
			}
		}
	}
	return out, ""
}

// The views of task.get (05#7): full, the default, and summary (P-20); argView names the argument
// on task.get and task.list.
const (
	ViewFull    = "full"
	ViewSummary = "summary"
	argView     = "view"
)

// ParseView reads task.get's view beside its include: whether the summary was asked for and, when
// the view is not one of the two or comes with include, the argument at fault and what is wrong.
func ParseView(view string, include []string) (summary bool, field, problem string) {
	switch {
	case view != "" && view != ViewFull && view != ViewSummary:
		return false, argView, view + " is not a view of task.get; view takes full or summary."
	case view == ViewSummary && len(include) > 0:
		return false, "include", "include needs view full; the summary view holds the last notes only."
	}
	return view == ViewSummary, "", ""
}

// TaskWithJSON is the task as TaskJSON, the operations open to the caller as surface names them,
// and the lists asked for beside its fields.
func TaskWithJSON(got ops.TaskWith, surface domain.Surface) map[string]any {
	out := WithFlags(TaskJSON(got.Task), got.Flags)
	out[keyAvailable] = operationNames(got.Operations, surface)
	addComments(out, got)
	if got.Attachments != nil {
		list := make([]map[string]any, 0, len(got.Attachments))
		for _, a := range got.Attachments {
			list = append(list, AttachmentJSON(a))
		}
		out[ops.IncludeAttachments] = list
	}
	if got.Links != nil {
		list := make([]map[string]any, 0, len(got.Links))
		for _, l := range got.Links {
			list = append(list, LinkJSON(l.Link, l.From, l.To))
		}
		out[ops.IncludeLinks] = list
	}
	if got.Children != nil {
		out[keyChildCounts] = map[string]any{"total": got.Children.Total, "open": got.Children.Open, "done": got.Children.Done, "dropped": got.Children.Dropped}
		out[keyClosable] = got.Children.Closable()
	}
	if got.Questions != nil {
		list := make([]map[string]any, 0, len(got.Questions))
		for _, q := range got.Questions {
			list = append(list, QuestionJSON(q))
		}
		out[ops.IncludeQuestions] = list
	}
	if got.ChildList != nil {
		list := make([]map[string]any, 0, len(got.ChildList))
		for _, ch := range got.ChildList {
			list = append(list, TaskSummaryJSON(ch))
		}
		out[ops.IncludeChildren] = list
	}
	return out
}

// addComments adds include=comments' list, and the cursor for the rest when more follow.
func addComments(out map[string]any, got ops.TaskWith) {
	if got.Comments == nil {
		return
	}
	list := make([]map[string]any, 0, len(got.Comments))
	for _, c := range got.Comments {
		list = append(list, CommentJSON(c))
	}
	out[ops.IncludeComments] = list
	if got.MoreComments {
		out[KeyCommentsNext] = got.Comments[len(got.Comments)-1].ID.String()
	}
}

// A parent's derived values on task.get (02#15, PC-5; W3-08a): the counts of its children by
// status group, and whether it could be closed now.
const (
	keyChildCounts = "child_counts"
	keyClosable    = "closable"
)

// KeyCommentsNext is the cursor comment.list goes on from when include=comments left some out
// (04#7.4); keyAvailable is 02#15's list.
const (
	KeyCommentsNext = "comments_next_cursor"
	keyAvailable    = "available_operations"
)

// ToolName is the MCP tool's name for a catalogue operation: task.create is task_create (05#5.1).
func ToolName(op string) string { return strings.ReplaceAll(op, ".", "_") }

// operationNames are available_operations as surface names them: tool names on MCP (05#5.6).
func operationNames(names []string, surface domain.Surface) []string {
	out := append([]string{}, names...)
	for i := range out {
		if surface == domain.SurfaceMCP {
			out[i] = ToolName(out[i])
		}
	}
	return out
}

// DecodeInherit takes task.create's inherit out of its arguments (PC-6): a list of group names, or
// nothing. A value that is not a list of strings is refused naming inherit.
func DecodeInherit(raw map[string]json.RawMessage) ([]string, error) {
	b, ok := raw[argInherit]
	if !ok {
		return nil, nil
	}
	delete(raw, argInherit)
	var groups []string
	if json.Unmarshal(b, &groups) != nil {
		return nil, &domain.RefusalError{
			Code: domain.CodeValidationFailed, Detail: "the task input is not valid",
			Fields: []domain.FieldProblem{{Field: argInherit, Code: domain.FieldWrongType, Problem: "must be a list of group names"}},
		}
	}
	return groups, nil
}

// argInherit is task.create's inherit argument.
const argInherit = "inherit"
