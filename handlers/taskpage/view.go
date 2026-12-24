package taskpage

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/brief"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Related is another task as the page shows it: key, title and status.
type Related struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// LinkRow is one link of the task: its kind, whether it points here (inbound), the note and the
// other task.
type LinkRow struct {
	ID      string  `json:"id"`
	Kind    string  `json:"kind"`
	Inbound bool    `json:"inbound"`
	Note    *string `json:"note"`
	Other   Related `json:"other"`
}

// Relations are the parent chain (nearest first), the children and the links.
type Relations struct {
	Parents  []Related `json:"parents"`
	Children []Related `json:"children"`
	Links    []LinkRow `json:"links"`
}

// Entry is one item of the timeline: a comment or an event, newest first (07#5 items 6 and 8).
type Entry struct {
	Kind       string          `json:"kind"`              // comment or event
	ID         string          `json:"id,omitempty"`      // a comment's id, for its editor
	Version    int64           `json:"version,omitempty"` // a comment's version, sent back with an edit
	Mine       bool            `json:"mine,omitempty"`    // the signed-in owner may edit this comment (CM-2)
	Edited     string          `json:"edited_at,omitempty"`
	At         string          `json:"at"`
	Who        string          `json:"who"`
	CommentKin string          `json:"comment_kind,omitempty"`
	Body       string          `json:"body,omitempty"`
	Action     string          `json:"action,omitempty"`
	Surface    string          `json:"surface,omitempty"`
	BreakGlass bool            `json:"break_glass,omitempty"`
	Changes    []domain.Change `json:"changes,omitempty"`
	Reason     *string         `json:"reason,omitempty"`
	FromStatus *string         `json:"from_status,omitempty"`
	ToStatus   *string         `json:"to_status,omitempty"`
}

// Timeline is the entries and whether older ones were left out.
type Timeline struct {
	Entries []Entry `json:"entries"`
	More    bool    `json:"more"`
}

// Attachment is one attachment as the page lists it. Href is set only for a file whose bytes Ergon
// holds; Opens says the browser shows it in place, else it is saved.
type Attachment struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Role      string  `json:"role"`
	Title     *string `json:"title"`
	URL       *string `json:"url"`
	Path      *string `json:"path"`
	FileName  *string `json:"file_name"`
	MediaType *string `json:"media_type"`
	SizeBytes *int64  `json:"size_bytes"`
	Href      *string `json:"href"`
	Opens     bool    `json:"opens"`
	AddedBy   string  `json:"added_by"`
	CreatedAt string  `json:"created_at"`
}

// taskJSON is every field of the task by name (02#4), and a parent's child counts.
func taskJSON(t domain.Task, children *ops.ChildCounts) map[string]any {
	out := make(map[string]any, len(domain.TaskFields())+1)
	for _, f := range domain.TaskFields() {
		out[f.Name] = plain(f.Get(&t))
	}
	if children != nil {
		out["child_counts"] = children
	}
	return out
}

// plain is a field's value in its JSON form: times RFC 3339 UTC, ids and statuses as strings.
func plain(v any) any {
	switch x := v.(type) {
	case time.Time:
		return stamp(x)
	case domain.Status:
		return string(x)
	case interface{ String() string }: // an id
		return x.String()
	}
	return v
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func related(t domain.Task) Related {
	return Related{Key: t.Key, Title: t.Title, Status: string(t.Status)}
}

// relations are the parent chain from task.bundle's parents (read with the brief) and the children
// and links from task.get's include.
func (rd *reader) relations(got ops.TaskWith) Relations {
	out := Relations{Parents: []Related{}, Children: []Related{}, Links: []LinkRow{}}
	for _, p := range rd.parents {
		out.Parents = append(out.Parents, Related{Key: p.Key, Title: p.Title, Status: string(p.Status)})
	}
	for _, ch := range got.ChildList {
		out.Children = append(out.Children, related(ch))
	}
	for _, l := range got.Links {
		inbound := l.To.ID == got.Task.ID
		other := l.To
		if inbound {
			other = l.From
		}
		out.Links = append(out.Links, LinkRow{ID: l.Link.ID.String(), Kind: l.Link.Kind, Inbound: inbound, Note: l.Link.Note, Other: related(other)})
	}
	return out
}

// brief is what a worker is told (task.bundle format=brief, 04#8.1) at the REST default budget,
// cut as REST cuts it; it keeps the bundle's parent chain for relations.
func (rd *reader) brief() (string, error) {
	got, err := rd.core.ReadBundle(rd.ctx, rd.caller, ops.TaskBundle{Task: rd.key, MaxBytes: ops.BundleBudgetAPI})
	rd.parents = got.Bundle.Parents
	fetch := func(key string, c domain.Cut) string {
		if c.Section == domain.SectionComments {
			return "GET /api/v1/tasks/" + key + "/comments"
		}
		return "GET /api/v1/tasks/" + key + "?include=" + c.Section
	}
	cut := domain.CutBundle(got.Bundle, got.Budget, func(b domain.Bundle) int { return len(brief.RenderBundle(b, fetch)) })
	return brief.RenderBundle(cut, fetch), err
}

// timeline is the task's first ops.PageMax comments and first ops.PageMax events together, newest
// first (07#5 items 6 and 8); More says either list has more. A comment.add event is left out: the
// comment itself is in the timeline.
func (rd *reader) timeline() (Timeline, error) {
	comments, cerr := rd.core.ListComments(rd.ctx, rd.caller, ops.CommentList{Task: rd.key, Limit: ops.PageMax})
	events, eerr := rd.core.TaskHistory(rd.ctx, rd.caller, rd.key, ops.Page{Limit: ops.PageMax})
	out := Timeline{Entries: make([]Entry, 0, len(comments.Comments)+len(events.Events)), More: comments.More || events.More}
	for _, c := range comments.Comments {
		out.Entries = append(out.Entries, rd.commentEntry(c))
	}
	for _, e := range events.Events {
		if e.Action != ops.OpCommentAdd {
			out.Entries = append(out.Entries, rd.eventEntry(e))
		}
	}
	slices.SortStableFunc(out.Entries, func(a, b Entry) int { return strings.Compare(b.At, a.At) })
	return out, errors.Join(cerr, eerr)
}

// commentEntry is a comment as the timeline shows it; Mine says the signed-in caller may edit it
// (CM-2: its author, or the owner for a comment made for the owner).
func (rd *reader) commentEntry(c domain.Comment) Entry {
	out := Entry{
		Kind: "comment", ID: c.ID.String(), Version: c.Version, At: stamp(c.CreatedAt), Who: rd.who(c.Author.String()),
		CommentKin: c.Kind, Body: c.Body, Mine: c.Author == rd.caller.ActorID || (c.OnBehalfOf != nil && rd.caller.ActorID == domain.OwnerActorID()),
	}
	if c.EditedAt != nil {
		out.Edited = stamp(*c.EditedAt)
	}
	return out
}

func (rd *reader) eventEntry(e domain.Event) Entry {
	out := Entry{
		Kind: "event", At: stamp(e.OccurredAt), Who: rd.who(e.Actor.String()), Action: e.Action, Surface: string(e.Surface),
		BreakGlass: e.Actor == domain.OwnerActorID() && e.Surface == domain.SurfaceUI, Changes: e.Changes, Reason: e.Reason,
	}
	if e.FromStatus != nil && e.ToStatus != nil {
		from, to := string(*e.FromStatus), string(*e.ToStatus)
		out.FromStatus, out.ToStatus = &from, &to
	}
	return out
}

// attachments are the task's first ops.PageMax attachments that are not removed, oldest first.
func (rd *reader) attachments() ([]Attachment, error) {
	page, err := rd.core.ListAttachments(rd.ctx, rd.caller, ops.AttachmentList{Task: rd.key, Limit: ops.PageMax})
	out := make([]Attachment, 0, len(page.Attachments))
	for _, a := range page.Attachments {
		var href *string
		if a.Kind == domain.AttachmentFile && a.RedactedAt == nil {
			href = new(filePath(a.ID.String()))
		}
		out = append(out, Attachment{
			ID: a.ID.String(), Kind: a.Kind, Role: a.Role, Title: a.Title, URL: a.URL, Path: a.Path, FileName: a.FileName,
			MediaType: a.MediaType, SizeBytes: a.SizeBytes, Href: href, Opens: href != nil && services.FileOpens(a), AddedBy: rd.who(a.AddedBy.String()), CreatedAt: stamp(a.CreatedAt),
		})
	}
	return out, err
}
