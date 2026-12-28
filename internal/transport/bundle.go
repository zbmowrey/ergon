package transport

import (
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/brief"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The formats of task.bundle (04#8.1): the object, the default, or the Markdown brief.
const (
	FormatJSON  = "json"
	FormatBrief = "brief"
)

// BundleJSON is the bundle as 04#8's object: its sections in the order of 02#16.3, no nulls and
// no empty sections (API-01's exception), and truncated listing each cut and where to read the rest.
type BundleJSON struct {
	Task                map[string]any   `json:"task"`
	Parents             []map[string]any `json:"parents,omitempty"`
	Dependencies        []map[string]any `json:"dependencies,omitempty"`
	Links               []map[string]any `json:"links,omitempty"`
	EarlierAttempts     []map[string]any `json:"earlier_attempts,omitempty"`
	Comments            []map[string]any `json:"comments,omitempty"`
	Attachments         []map[string]any `json:"attachments,omitempty"`
	Questions           []map[string]any `json:"questions,omitempty"`
	AvailableOperations []string         `json:"available_operations,omitempty"`
	Truncated           []map[string]any `json:"truncated,omitempty"`
}

// BundleBody is the bundle cut to the budget by the bytes of its JSON, on surface.
func BundleBody(got ops.BundleRead, surface domain.Surface) BundleJSON {
	return bundleJSON(cutJSON(got, surface), surface)
}

func cutJSON(got ops.BundleRead, surface domain.Surface) domain.Bundle {
	size := func(b domain.Bundle) int {
		j, err := json.Marshal(bundleJSON(b, surface))
		if err != nil {
			panic("transport: a bundle did not encode") // only our own maps and strings
		}
		return len(j)
	}
	return domain.CutBundle(got.Bundle, got.Budget, size)
}

// BriefBody is the bundle as the Markdown brief cut to the budget by its bytes (04#8.1), and its
// cuts as BundleJSON's truncated.
func BriefBody(got ops.BundleRead, surface domain.Surface) (string, []map[string]any) {
	fetch := func(key string, c domain.Cut) string { return Fetch(surface, key, c) }
	cut := cutBrief(got, surface)
	return brief.RenderBundle(cut, fetch), truncated(cut, surface)
}

func cutBrief(got ops.BundleRead, surface domain.Surface) domain.Bundle {
	fetch := func(key string, c domain.Cut) string { return Fetch(surface, key, c) }
	return domain.CutBundle(got.Bundle, got.Budget, func(b domain.Bundle) int { return len(brief.RenderBundle(b, fetch)) })
}

// Fetch is the route (REST) or tool call (MCP) that returns what a cut left out (04#8, 05#9.3);
// an attachment's text is its file's bytes, by the id its row still carries.
func Fetch(surface domain.Surface, key string, c domain.Cut) string {
	switch {
	case c.Section == domain.SectionAttachments && surface == domain.SurfaceMCP:
		return `attachment_download {"attachment":"<id>"}, for each attachment's id`
	case c.Section == domain.SectionAttachments:
		return "GET /api/v1/attachments/<id>/content, for each attachment's id"
	}
	if c.Section == domain.SectionEarlier && surface == domain.SurfaceMCP {
		return `attempt_list {"task":["` + key + `"]}`
	} else if c.Section == domain.SectionEarlier {
		return "GET /api/v1/attempts?task=" + key
	}
	if surface == domain.SurfaceMCP {
		if c.Section == domain.SectionComments {
			return `comment_list {"task":"` + key + `"}`
		}
		return `task_get {"task":"` + key + `","include":["` + c.Section + `"]}`
	}
	if c.Section == domain.SectionComments {
		return "GET /api/v1/tasks/" + key + "/comments"
	}
	return "GET /api/v1/tasks/" + key + "?include=" + c.Section
}

func bundleJSON(b domain.Bundle, surface domain.Surface) BundleJSON {
	out := BundleJSON{Task: Compact(WithFlags(TaskJSON(b.Task), b.Flags)), AvailableOperations: operationNames(b.Operations, surface), Truncated: truncated(b, surface)}
	for _, p := range b.Parents {
		out.Parents = append(out.Parents, Compact(map[string]any{fieldKey: p.Key, fieldTitle: p.Title, "goal": orNil(p.Goal)}))
	}
	for _, d := range b.Dependencies {
		out.Dependencies = append(out.Dependencies, relatedJSON(d))
	}
	for _, l := range b.Links {
		row := relatedJSON(l.Other)
		row[fieldKind], row["direction"] = l.Kind, map[bool]string{false: "out", true: "in"}[l.Inbound]
		out.Links = append(out.Links, row)
	}
	for _, a := range b.EarlierAttempts {
		out.EarlierAttempts = append(out.EarlierAttempts, earlierJSON(a))
	}
	for _, c := range b.Comments {
		row := Compact(CommentJSON(c.Comment))
		row["author_handle"] = c.Author
		out.Comments = append(out.Comments, row)
	}
	for _, a := range b.Attachments {
		out.Attachments = append(out.Attachments, bundleAttachmentJSON(a))
	}
	for _, q := range b.Questions {
		out.Questions = append(out.Questions, Compact(QuestionJSON(ops.QuestionView{
			Question: q.Question, AskedBy: q.AskedBy, AnsweredBy: q.AnsweredBy, AnsweredOnBehalfOf: q.AnsweredOnBehalfOf,
			LastEventSeq: b.Task.LastEventSeq,
		})))
	}
	return out
}

// earlierJSON is an ended attempt as the bundle shows it (04#8): its number, how and when it ended
// and by whom, and its result; a field with no value is left out.
func earlierJSON(e domain.BundleAttempt) map[string]any {
	a := e.Attempt
	row := Compact(map[string]any{
		fieldNumber: a.Number, fieldOutcome: orNil(a.Outcome), fieldSummary: orNil(a.Summary), fieldVerified: orNil(a.Verified),
		fieldNext: orNil(a.Next), "end_note": orNil(a.EndNote), "ended_by": orNil(e.EndedBy), "ended_at": orNil(a.EndedAt),
	})
	if a.Changed != nil { // [] says none; left out: not reported (05#6)
		row[fieldChanged] = a.Changed
	}
	if a.Commits != nil {
		row[fieldCommits] = a.Commits
	}
	if a.Findings != nil {
		row[fieldFindings] = a.Findings
	}
	return row
}

func relatedJSON(t domain.BundleTask) map[string]any {
	return map[string]any{fieldKey: t.Key, fieldTitle: t.Title, fieldStatus: string(t.Status)}
}

// bundleAttachmentJSON is an attachment's fields, a file's own among them, and its text when held.
func bundleAttachmentJSON(a domain.BundleAttachment) map[string]any {
	row := AttachmentJSON(a.Attachment)
	at := a.Attachment
	row["file_name"], row["media_type"], row["sha256"] = orNil(at.FileName), orNil(at.MediaType), orNil(at.SHA256)
	if at.SizeBytes != nil {
		row["size_bytes"] = *at.SizeBytes
	}
	if a.Text != nil {
		row["text"] = *a.Text
	}
	return Compact(row)
}

func truncated(b domain.Bundle, surface domain.Surface) []map[string]any {
	var out []map[string]any
	for _, c := range b.Cuts {
		out = append(out, map[string]any{"section": c.Section, "omitted": brief.Omitted(c), "fetch": Fetch(surface, b.Task.Key, c)})
	}
	return out
}

// ParseBundle reads task.bundle's query on REST (04#8): max_bytes and format; any other name is
// refused, as a wrong value.
func ParseBundle(values url.Values) (maxBytes int, format string, err error) {
	format = FormatJSON
	for name, v := range values {
		switch {
		case name == "max_bytes":
			if maxBytes, err = strconv.Atoi(v[0]); err != nil {
				return 0, "", &ParamError{Name: name, Code: domain.FieldWrongType, Problem: "must be a whole number of bytes"}
			}
		case name == "format" && (v[0] == FormatJSON || v[0] == FormatBrief):
			format = v[0]
		case name == "format":
			return 0, "", &ParamError{Name: name, Code: domain.FieldNotAllowed, Problem: "must be json or brief"}
		default:
			return 0, "", &ParamError{Name: name, Code: domain.FieldUnknown, Problem: "is not an argument of task.bundle"}
		}
	}
	return maxBytes, format, nil
}
