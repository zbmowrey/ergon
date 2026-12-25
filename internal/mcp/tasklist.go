package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// TaskListInput is task_list's arguments (05#7): REST's filters by 05's names, a list where REST
// repeats a parameter.
type TaskListInput struct {
	Status        []string `json:"status,omitempty"`
	StatusGroup   string   `json:"status_group,omitempty"`
	Type          []string `json:"type,omitempty"`
	Priority      []string `json:"priority,omitempty"`
	Lane          []string `json:"lane,omitempty"`
	Project       []string `json:"project,omitempty"`
	Repo          []string `json:"repo,omitempty"`
	Area          []string `json:"area,omitempty"`
	Effort        []string `json:"reasoning_effort,omitempty"`
	AgentKind     []string `json:"agent_kind,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	Parent        string   `json:"parent,omitempty"`
	CreatedAfter  string   `json:"created_after,omitempty"`
	CreatedBefore string   `json:"created_before,omitempty"`
	UpdatedAfter  string   `json:"updated_after,omitempty"`
	DueBefore     string   `json:"due_before,omitempty"`
	Attention     []string `json:"attention,omitempty"`
	Holder        []string `json:"holder,omitempty"`
	Flag          []string `json:"flag,omitempty"`
	Waiting       *bool    `json:"waiting_on_owner,omitempty"`
	Order         string   `json:"order,omitempty"`
	Direction     string   `json:"direction,omitempty"`
	Fields        []string `json:"fields,omitempty"`
	Limit         int      `json:"limit,omitempty"`
	Cursor        string   `json:"cursor,omitempty"`
}

// TaskListPage is task_list's answer: the rows, next_cursor when more follow, and truncated when
// the page ended early to stay within listBytes (05#9).
type TaskListPage struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor,omitempty"`
	Truncated  bool             `json:"truncated,omitempty"`
}

// task_list's page (05#9): 20 rows unless asked, at most 100, at most 32 KB.
const (
	listDefault = 20
	listMax     = 100
	listBytes   = 32 << 10
)

const argLane = "lane"

func taskListTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskList: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, in TaskListInput) (*sdk.CallToolResult, TaskListPage, error) {
				c := caller(req)
				args, err := listArgs(in)
				var page ops.TaskPage
				if err == nil {
					page, err = core.ListTasks(ctx, c, ops.TaskList{
						Query: args.Query, Parent: args.Parent, CreatedBy: args.CreatedBy, After: args.After, Limit: args.Limit, QueryID: args.QueryID,
						Attention: args.Attention, FlagCodes: args.FlagCodes,
					})
				}
				if err != nil {
					return toolError(ctx, c, err), TaskListPage{}, nil
				}
				return nil, listPage(page, in.Fields), nil
			})
		},
	}
}

// listArgs reads the arguments as REST's parameters, so both surfaces take one query.
func listArgs(in TaskListInput) (transport.TaskListArgs, error) {
	switch {
	case in.Limit == 0:
		in.Limit = listDefault
	case in.Limit < 0 || in.Limit > listMax:
		return transport.TaskListArgs{}, invalid("limit", domain.FieldOutOfRange, "must be from 1 to 100")
	}
	for _, f := range in.Fields {
		if _, ok := domain.FieldNamed(f); !ok {
			return transport.TaskListArgs{}, invalid("fields", domain.FieldNotAllowed, f+" is not a field of the task")
		}
	}
	sort, err := sortOf(in.Order, in.Direction)
	if err != nil {
		return transport.TaskListArgs{}, err
	}
	v := url.Values{"limit": {strconv.Itoa(in.Limit)}}
	for name, values := range map[string][]string{
		"status": in.Status, "status_group": {in.StatusGroup}, "type": in.Type, "priority": in.Priority, argLane: in.Lane,
		"project": in.Project, "repo": in.Repo, "area": in.Area, "reasoning_effort": in.Effort, "agent_kind": in.AgentKind, "tag": in.Tags, "parent": {in.Parent},
		"created_after": {in.CreatedAfter}, "created_before": {in.CreatedBefore}, "updated_after": {in.UpdatedAfter},
		"due_before": {in.DueBefore}, "sort": {sort}, "cursor": {in.Cursor}, transport.KeyAttention: in.Attention,
	} {
		for _, x := range values {
			if x != "" {
				v.Add(name, x)
			}
		}
	}
	addDerived(v, in)
	args, err := transport.ParseTaskList(v)
	if p := (*transport.ParamError)(nil); errors.As(err, &p) {
		name := map[string]string{"tag": "tags", "sort": "order"}[p.Name]
		return args, invalid(cmp(name, p.Name), p.Code, p.Problem)
	}
	return args, err
}

// addDerived adds holder, flag and waiting_on_owner; an empty name is refused, not dropped.
func addDerived(v url.Values, in TaskListInput) {
	for name, values := range map[string][]string{"holder": in.Holder, transport.ArgFlag: in.Flag} {
		if len(values) > 0 {
			v[name] = values
		}
	}
	if in.Waiting != nil {
		v.Set(transport.ArgWaiting, strconv.FormatBool(*in.Waiting))
	}
}

// sortOf is REST's sort for 05's order and direction; age_in_status runs against status_changed_at.
func sortOf(order, direction string) (string, error) {
	desc := direction == "desc"
	if direction != "" && direction != "asc" && !desc {
		return "", invalid("direction", domain.FieldNotAllowed, "takes asc or desc")
	}
	switch order {
	case "", "order", "updated_at", "created_at", "due_at":
	case "age_in_status":
		order, desc = "status_changed_at", !desc
	default:
		return "", invalid("order", domain.FieldNotAllowed, "takes order, updated_at, created_at, age_in_status or due_at")
	}
	if desc {
		return "-" + cmp(order, "order"), nil
	}
	return order, nil
}

func cmp(s, otherwise string) string {
	if s == "" {
		return otherwise
	}
	return s
}

// listPage is the page's rows, ended early once the next row would pass listBytes.
func listPage(p ops.TaskPage, fields []string) TaskListPage {
	out := TaskListPage{Items: make([]map[string]any, 0, len(p.Tasks)), NextCursor: p.NextCursor()}
	size := 0
	for i, t := range p.Tasks {
		full := transport.WithFlags(transport.TaskJSON(t), transport.FlagsAt(p.Flags, i))
		row := map[string]any{}
		for _, name := range append(contract.RowFields(), fields...) {
			row[name] = full[name]
		}
		row = transport.Compact(row)
		b, _ := json.Marshal(row) //nolint:errchkjson // a task's JSON always encodes
		if size += len(b); i > 0 && size > listBytes {
			out.Truncated, out.NextCursor = true, p.CursorAfter(p.Tasks[i-1])
			break
		}
		out.Items = append(out.Items, row)
	}
	return out
}
