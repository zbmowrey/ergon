package transport

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// ParamError is an argument the adapter cannot read: REST answers it 400 invalid_parameter
// naming it (04#7.2), MCP a tool error naming it.
type ParamError struct {
	Name    string
	Code    domain.FieldCode
	Problem string
}

func (e *ParamError) Error() string { return e.Name + " " + e.Problem }

// TaskListArgs is task.list's arguments read: the query, the references the core resolves, the
// page asked for, and QueryID, the fingerprint a cursor of this query carries.
type TaskListArgs struct {
	Query domain.TaskQuery
	// Parent is the parent's id or key (parent=none is Query.Filter.TopLevel); CreatedBy an
	// actor's handle.
	Parent, CreatedBy *string
	After             *domain.Position
	Limit             int
	QueryID           string
	Full              bool
	// Attention and FlagCodes are derived (02#15), so the core applies them, not the store.
	Attention []domain.Attention
	FlagCodes []domain.FlagCode
}

// taskListParams are the names task.list takes (04#7.1 to 7.3); the filters on what later phases
// build (eligible, linked_to) come with them.
var taskListParams = []string{ //nolint:gochecknoglobals // a read-only list of names
	"status", "status_group", "include_closed", "type", "priority", "lane", "project", "repo", "area", "risk",
	"resolution", "reasoning_effort", "agent_kind", "tag", "any_tag", "parent", "deleted", "created_by", "external_ref", "created_after",
	"created_before", "updated_after", "closed_after", "due_before", KeyAttention, argView, "sort", argLimit, argCursor,
	argHolder, ArgFlag, ArgWaiting,
}

// The page's arguments.
const (
	argLimit  = "limit"
	argCursor = "cursor"
)

// The filters on the open attempt, the flags and what waits on the owner.
const (
	argHolder  = "holder"
	ArgFlag    = "flag"
	ArgWaiting = "waiting_on_owner"
)

// pageParams name the page, not the query: a cursor holds across them.
var pageParams = []string{"view", argLimit, argCursor} //nolint:gochecknoglobals // a read-only list of names

// ParseTaskList reads task.list's arguments by name, as REST's query holds them: a repeated name
// or values separated by commas mean "any of". A name or a value it does not take is refused.
func ParseTaskList(values map[string][]string) (TaskListArgs, error) {
	p := &listParser{values: values}
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if !slices.Contains(taskListParams, name) {
			p.bad(name, domain.FieldUnknown, "is not an argument of task.list")
		}
	}
	var a TaskListArgs
	p.filter(&a)
	p.page(&a, values)
	if p.err != nil {
		return TaskListArgs{}, p.err
	}
	return a, nil
}

// filter reads the filters and the references the core resolves.
func (p *listParser) filter(a *TaskListArgs) {
	f := &a.Query.Filter
	f.Statuses = enumWords[domain.Status](p, "status", "status")
	for _, g := range p.words("status_group") {
		s, ok := domain.StatusesOf(domain.StatusGroup(g))
		if !ok {
			p.bad("status_group", domain.FieldNotAllowed, "takes backlog, queued, active, waiting, closed or open")
		}
		f.Statuses = append(f.Statuses, s...)
	}
	f.IncludeClosed = p.boolean("include_closed")
	f.Types, f.Priorities = enumWords[domain.TaskType](p, "type", "task_type"), enumWords[domain.Priority](p, "priority", "priority")
	f.Risks, f.Resolutions = enumWords[domain.Risk](p, "risk", "risk"), enumWords[domain.Resolution](p, "resolution", "resolution")
	f.Lanes, f.Projects, f.Repos, f.Areas = p.words("lane"), p.words("project"), p.words("repo"), p.words("area")
	f.Efforts, f.AgentKinds = enumWords[domain.ReasoningEffort](p, "reasoning_effort", "reasoning_effort"), p.words("agent_kind")
	f.Tags, f.AnyTags = tagNames(p.words("tag")), tagNames(p.words("any_tag"))
	if a.Parent = p.one("parent"); a.Parent != nil && *a.Parent == "none" {
		a.Parent, f.TopLevel = nil, true
	}
	a.CreatedBy, f.ExternalRef = p.one("created_by"), p.one("external_ref")
	f.CreatedAfter, f.CreatedBefore, f.UpdatedAfter = p.time("created_after"), p.time("created_before"), p.time("updated_after")
	f.ClosedAfter, f.DueBefore = p.time("closed_after"), p.time("due_before")
	f.Deleted = domain.Deleted(p.choice("deleted", "exclude", "include", "only"))
	for _, w := range p.words(KeyAttention) {
		if w != string(domain.AttentionSlow) && w != string(domain.AttentionStuck) {
			p.bad(KeyAttention, domain.FieldNotAllowed, "takes slow or stuck")
		}
		a.Attention = append(a.Attention, domain.Attention(w))
	}
	for _, w := range p.words(ArgFlag) {
		if !slices.Contains(domain.FlagCodes(), domain.FlagCode(w)) {
			p.bad(ArgFlag, domain.FieldNotAllowed, w+" is not a flag")
		}
		a.FlagCodes = append(a.FlagCodes, domain.FlagCode(w))
	}
	f.Holders = p.words(argHolder)
	if p.one(ArgWaiting) != nil {
		f.WaitingOnOwner = new(p.boolean(ArgWaiting))
	}
}

// page reads the view, the sort, the limit and the cursor, which must belong to this query.
func (p *listParser) page(a *TaskListArgs, values map[string][]string) {
	a.Full = p.choice("view", "summary", "full") == "full"
	sort, ok := domain.ParseSort(deref(p.one("sort")))
	if !ok {
		p.bad("sort", domain.FieldNotAllowed, "takes order, created_at, updated_at, status_changed_at, due_at or number, each with - for descending")
	}
	a.Query.Sort = sort
	if n := p.one(argLimit); n != nil {
		var err error
		if a.Limit, err = strconv.Atoi(*n); err != nil {
			p.bad(argLimit, domain.FieldWrongType, "must be a whole number")
		}
	}
	a.QueryID = queryID(values)
	if c := p.one(argCursor); c != nil && p.err == nil {
		after, err := sort.ParseCursor(*c, a.QueryID)
		if err != nil {
			p.bad(argCursor, domain.FieldMalformed, "is not a cursor of this list: send the filters and sort it was made with")
		}
		a.After = &after
	}
}

// TaskSummaryJSON is t in the summary view: TaskJSON with only domain.SummaryFields.
func TaskSummaryJSON(t domain.Task) map[string]any {
	full := TaskJSON(t)
	out := make(map[string]any, len(domain.SummaryFields()))
	for _, name := range domain.SummaryFields() {
		out[name] = full[name]
	}
	return out
}

// queryID is a fingerprint of the arguments that choose and order the tasks, whatever their order.
func queryID(values map[string][]string) string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if slices.Contains(pageParams, name) {
			continue
		}
		var words []string
		for _, v := range values[name] {
			words = append(words, strings.Split(v, ",")...)
		}
		slices.Sort(words)
		h.Write([]byte(name + "=" + strings.Join(slices.Compact(words), ",") + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// listParser keeps the first argument it could not read.
type listParser struct {
	values map[string][]string
	err    error
}

func (p *listParser) bad(name string, code domain.FieldCode, problem string) {
	if p.err == nil {
		p.err = &ParamError{Name: name, Code: code, Problem: problem}
	}
}

// words are the name's values, split at commas; an empty value is refused.
func (p *listParser) words(name string) []string {
	var out []string
	for _, v := range p.values[name] {
		for w := range strings.SplitSeq(v, ",") {
			if w == "" {
				p.bad(name, domain.FieldMalformed, "has an empty value")
			}
			out = append(out, w)
		}
	}
	return out
}

// tagNames reads tag filters as a task's tags are stored (02#6, P-06 criterion 2).
func tagNames(words []string) []string {
	for i, w := range words {
		words[i] = domain.TagName(w)
	}
	return words
}

// one is the name's one value, nil when it is not sent.
func (p *listParser) one(name string) *string {
	values := p.values[name]
	switch {
	case len(values) == 0:
		return nil
	case len(values) > 1:
		p.bad(name, domain.FieldNotAllowed, "takes one value")
	}
	return &values[0]
}

func (p *listParser) choice(name string, allowed ...string) string {
	v := p.one(name)
	switch {
	case v == nil:
		return allowed[0]
	case !slices.Contains(allowed, *v):
		p.bad(name, domain.FieldNotAllowed, "takes "+strings.Join(allowed, ", "))
	}
	return *v
}

func (p *listParser) boolean(name string) bool {
	return p.choice(name, "false", "true") == "true"
}

func (p *listParser) time(name string) *time.Time {
	v := p.one(name)
	if v == nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, *v)
	if err != nil {
		p.bad(name, domain.FieldMalformed, "must be an RFC 3339 time with its zone")
		return nil
	}
	t = domain.StorageTime(t)
	return &t
}

// enumWords are the name's values, each a value of the enum.
func enumWords[T ~string](p *listParser, name, enum string) []T {
	e, _ := domain.EnumNamed(enum)
	var out []T
	for _, w := range p.words(name) {
		if !e.Has(w) {
			p.bad(name, domain.FieldNotAllowed, w+" is not a value of "+enum)
		}
		out = append(out, T(w))
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
