package ops

import (
	"context"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskBundle reads a task's context bundle (02#16.3, 04#8, 05#9.3; C-06, C-07).
const OpTaskBundle = "task.bundle"

// The budgets of a bundle in bytes of its encoding (API-13, MCP-10): each surface's default and
// most; BundleBudgetMin is the least on both.
const (
	BundleBudgetMin    = 16 << 10
	BundleBudgetAPI    = 256 << 10
	BundleBudgetAPIMax = 2 << 20
	BundleBudgetMCP    = 64 << 10
	BundleBudgetMCPMax = 200 << 10
)

// TaskBundle is what task.bundle takes: the task by id or key, and max_bytes (0: the surface's
// default).
type TaskBundle struct {
	Task     string
	MaxBytes int
}

// BundleRead is task.bundle's answer before its encoding: the whole bundle and the budget the
// adapter cuts it to, by the bytes of its own encoding (domain.CutBundle: one cut order, MCP-11).
type BundleRead struct {
	Bundle domain.Bundle
	Budget int
}

// ReadBundle reads a task's context bundle (C-06): the task, its parents, its dependencies and other
// links with each task's key, title and status, its comments with their authors, its context
// attachments and the task operations the caller may call. A read writes nothing, so it never
// advances notified_seq (04#8).
func (c *Core) ReadBundle(ctx context.Context, caller domain.Caller, in TaskBundle) (BundleRead, error) {
	return read(ctx, c, caller, OpTaskBundle, func(ctx context.Context) (BundleRead, error) {
		budget, err := bundleBudget(caller.Surface, in.MaxBytes)
		if err != nil {
			return BundleRead{}, err
		}
		t, err := c.taskOrClosest(ctx, in.Task)
		if err != nil {
			return BundleRead{}, err
		}
		b := domain.Bundle{Task: t}
		for _, fill := range []func(context.Context, *domain.Bundle) error{c.bundleParents, c.bundleLinks, c.bundleEarlier, c.bundleComments, c.bundleAttachments, c.bundleQuestions} {
			if ferr := fill(ctx, &b); ferr != nil {
				return BundleRead{}, ferr
			}
		}
		if b.Operations, err = c.taskOperations(ctx, caller, &t); err == nil {
			b.Flags, err = c.flagOf(ctx, t)
		}
		return BundleRead{Bundle: b, Budget: budget}, err
	})
}

// bundleBudget is max_bytes on surface: its default when 0, else within BundleBudgetMin and the
// surface's most.
func bundleBudget(surface domain.Surface, asked int) (int, error) {
	def, most, words := BundleBudgetAPI, BundleBudgetAPIMax, "16384 to 2097152"
	if surface == domain.SurfaceMCP {
		def, most, words = BundleBudgetMCP, BundleBudgetMCPMax, "16384 to 204800"
	}
	switch {
	case asked == 0:
		return def, nil
	case asked < BundleBudgetMin || asked > most:
		return 0, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "max_bytes is out of range", Fields: []domain.FieldProblem{
			{Field: "max_bytes", Code: domain.FieldOutOfRange, Problem: "must be from " + words + " bytes"},
		}}
	}
	return asked, nil
}

// bundleParents is the chain of parents, nearest first, each with its goal.
func (c *Core) bundleParents(ctx context.Context, b *domain.Bundle) error {
	for p := b.Task.ParentID; p != nil && len(b.Parents) <= domain.ParentDepthMax; {
		pt, err := c.task(ctx, p.String())
		if err != nil {
			return err
		}
		r := relatedTask(pt)
		r.Goal = pt.Goal
		b.Parents = append(b.Parents, r)
		p = pt.ParentID
	}
	return nil
}

// bundleLinks are the task's depends_on links out of it as Dependencies, and its other links from
// either end, each with the other task.
func (c *Core) bundleLinks(ctx context.Context, b *domain.Bundle) error {
	links, err := c.ports.Links.TaskLinks(ctx, b.Task.ID)
	if err != nil {
		return err
	}
	for _, l := range links {
		inbound := l.To == b.Task.ID
		other, err := c.task(ctx, map[bool]uuid.UUID{false: l.To, true: l.From}[inbound].String())
		if err != nil {
			return err
		}
		if !inbound && l.Kind == domain.LinkDependsOn {
			b.Dependencies = append(b.Dependencies, relatedTask(other))
			continue
		}
		b.Links = append(b.Links, domain.BundleLink{Kind: l.Kind, Inbound: inbound, Other: relatedTask(other)})
	}
	return nil
}

func relatedTask(t domain.Task) domain.BundleTask {
	return domain.BundleTask{Key: t.Key, Title: t.Title, Status: t.Status}
}

// bundleComments are every comment on the task, oldest first, each with its author's handle.
func (c *Core) bundleComments(ctx context.Context, b *domain.Bundle) error {
	handles := map[uuid.UUID]string{}
	q := CommentQuery{Task: b.Task.ID, Limit: PageMax}
	for {
		page, err := c.ports.Comments.TaskComments(ctx, q)
		if err != nil {
			return err
		}
		for _, cm := range page {
			if _, known := handles[cm.Author]; !known {
				a, err := c.ports.Actors.Actor(ctx, cm.Author)
				if err != nil {
					return err
				}
				handles[cm.Author] = a.Handle
			}
			b.Comments = append(b.Comments, domain.BundleComment{Comment: cm, Author: handles[cm.Author]})
		}
		if len(page) < q.Limit {
			return nil
		}
		q.After = &page[len(page)-1]
	}
}

// bundleAttachments are the task's attachments of role context that are not removed, oldest
// first. A text file's text joins them with the bytes' store (W3-05).
func (c *Core) bundleAttachments(ctx context.Context, b *domain.Bundle) error {
	all, err := c.ports.Attachments.TaskAttachments(ctx, b.Task.ID)
	for _, a := range all {
		if err == nil && a.Role == domain.RoleContext && a.RemovedAt == nil {
			item := domain.BundleAttachment{Attachment: a}
			item.Text, err = c.shortText(ctx, a)
			b.Attachments = append(b.Attachments, item)
		}
	}
	return err
}

// bundleEarlier are the task's ended attempts with their results, newest first, each with the
// handle of who ended it (04#8; C-06 criterion 1: every earlier attempt's result).
func (c *Core) bundleEarlier(ctx context.Context, b *domain.Bundle) error {
	all, err := c.ports.Attempts.TaskAttempts(ctx, b.Task.ID)
	if err != nil {
		return err
	}
	for _, a := range slices.Backward(all) {
		if a.Open() {
			continue
		}
		row := domain.BundleAttempt{Attempt: a}
		if a.EndedBy != nil {
			by, err := c.ports.Actors.Actor(ctx, *a.EndedBy)
			if err != nil {
				return err
			}
			row.EndedBy = &by.Handle
		}
		b.EarlierAttempts = append(b.EarlierAttempts, row)
	}
	return nil
}

// bundleQuestions are the task's questions with their answers, open ones first (04#8; C-11
// criterion 3: the next attempt's context holds the question and the answer).
func (c *Core) bundleQuestions(ctx context.Context, b *domain.Bundle) error {
	views, err := c.taskQuestions(ctx, &b.Task)
	for _, v := range views {
		b.Questions = append(b.Questions, domain.BundleQuestion{
			Question: v.Question, AskedBy: v.AskedBy, AnsweredBy: v.AnsweredBy, AnsweredOnBehalfOf: v.AnsweredOnBehalfOf,
		})
	}
	return err
}

// shortText is a text file's text when it is at most BundleTextMax bytes of UTF-8, else nil (C-06).
func (c *Core) shortText(ctx context.Context, a domain.Attachment) (*string, error) {
	if a.Kind != domain.AttachmentFile || *a.SizeBytes > domain.BundleTextMax || !domain.TextMediaType(*a.MediaType) {
		return nil, nil
	}
	body, err := c.ports.Blobs.OpenBlob(ctx, a.ID)
	var b []byte
	if err == nil {
		defer body.Close() //nolint:errcheck // a reader of chunk rows: closing it frees nothing that can fail
		b, err = io.ReadAll(io.LimitReader(body, domain.BundleTextMax))
	}
	if err != nil || !utf8.Valid(b) {
		return nil, err
	}
	return new(string(b)), nil
}

// taskOperations are the operations on one task that the caller's capabilities and the task's state
// allow now (available_operations; decision ERG-2348): those MCP offers for a caller there, else
// REST's. Filing, listing and searching are not about one task, so they are not among them.
func (c *Core) taskOperations(ctx context.Context, caller domain.Caller, t *domain.Task) ([]string, error) {
	caps, err := c.Capabilities(ctx, caller)
	if err != nil {
		return nil, err
	}
	surface := domain.SurfaceAPI
	if caller.Surface == domain.SurfaceMCP {
		surface = domain.SurfaceMCP
	}
	notOne := []string{OpTaskCreate, OpTaskCreateBatch, OpTaskList, OpTaskSearch, OpTaskCount}
	out := []string{}
	for _, e := range Catalogue() {
		about := strings.HasPrefix(e.Name, "task.") || strings.HasPrefix(e.Name, "comment.") ||
			strings.HasPrefix(e.Name, "attachment.") || strings.HasPrefix(e.Name, "link.")
		if about && slices.Contains(e.Surfaces, surface) && !slices.Contains(notOne, e.Name) && e.Allows(caps) && domain.Offered(t, e.Name) {
			out = append(out, e.Name)
		}
	}
	return out, nil
}
