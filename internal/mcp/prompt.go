package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// promptBytes caps what a prompt fills itself with (05#12); triage lists at most triageRows tasks,
// task_list's default page (05#9.2).
const (
	promptBytes = 32 << 10
	triageRows  = listDefault
)

// prompt is one prompt of 05#12: what the caller needs to see it, and what it gives the model.
// Prompts never write; each reads with the caller's token. work_task and owner_queue come with
// the queue, attempts and questions of phase 4 (W3-11a).
type prompt struct {
	def   *sdk.Prompt
	needs domain.Capability
	fill  func(ctx context.Context, c domain.Caller, args map[string]string) (string, error)
}

func prompts(core *ops.Core) []prompt {
	return []prompt{
		{
			def: &sdk.Prompt{
				Name: "file_task", Description: "File the owner's request as a task: look for a duplicate first, keep the words verbatim",
				Arguments: []*sdk.PromptArgument{
					{Name: "words", Description: "The owner's request, as they wrote it", Required: true},
					{Name: "project", Description: "The project to file it under"},
				},
			},
			needs: domain.CapProduce, fill: fileTask,
		},
		{
			def: &sdk.Prompt{
				Name: "triage", Description: "The blocked tasks, each with what it waits for, and the choices for each",
				Arguments: []*sdk.PromptArgument{{Name: "lane", Description: "Only this lane's blocked tasks"}},
			},
			needs: domain.CapRead, fill: triage(core),
		},
		{
			def: &sdk.Prompt{
				Name: "brief", Description: "A task's brief in Conductor's format, as task_bundle with format brief",
				Arguments: []*sdk.PromptArgument{{Name: "task", Description: "The task's key or id", Required: true}},
			},
			needs: domain.CapRead, fill: briefPrompt(core),
		},
	}
}

func addPrompts(s *sdk.Server, core *ops.Core) {
	for _, p := range prompts(core) {
		s.AddPrompt(p.def, promptHandler(core, p))
	}
}

// promptHandler answers prompts/get for p: refused unless the caller holds what p needs and gave
// every required argument, else one user message with what p fills itself with.
func promptHandler(core *ops.Core, p prompt) sdk.PromptHandler {
	return func(ctx context.Context, req *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
		c := callerOf(req.Extra)
		text, err := p.get(ctx, core, c, req.Params.Arguments)
		if err != nil {
			return nil, rpcError(ctx, c, "", err)
		}
		return &sdk.GetPromptResult{
			Description: p.def.Description,
			Messages:    []*sdk.PromptMessage{{Role: "user", Content: &sdk.TextContent{Text: text}}},
		}, nil
	}
}

func (p prompt) get(ctx context.Context, core *ops.Core, c domain.Caller, args map[string]string) (string, error) {
	caps, err := core.Capabilities(ctx, c)
	if err != nil {
		return "", err
	}
	if !slices.Contains(caps, p.needs) {
		return "", &domain.RefusalError{
			Code: domain.CodeForbidden, Detail: "the prompt " + p.def.Name + " needs the " + string(p.needs) + " capability",
		}
	}
	for _, a := range p.def.Arguments {
		if a.Required && strings.TrimSpace(args[a.Name]) == "" {
			return "", invalid(a.Name, domain.FieldRequired, "is required by the prompt "+p.def.Name)
		}
	}
	return p.fill(ctx, c, args)
}

// fileTask gives the filing steps of P-01 and P-20 around the owner's words.
func fileTask(_ context.Context, _ domain.Caller, args map[string]string) (string, error) {
	var b strings.Builder
	b.WriteString("File the owner's request below as an Ergon task.\n\n")
	b.WriteString("1. Call task_search with the request's main words (limit 10). If a task already covers it, name its key and title to the owner and stop.\n")
	b.WriteString("2. Otherwise call task_create with a short title, owner_words set to the request exactly as written below")
	if p := strings.TrimSpace(args["project"]); p != "" {
		fmt.Fprintf(&b, ", project %q", p)
	}
	b.WriteString(" and a fresh idempotency_key. It starts in inbox; only if the owner said it is ready, call task_ready on it.\n")
	b.WriteString("3. Call task_get with view summary on the new task and confirm it to the owner in one line.\n\n")
	b.WriteString("The owner's request, verbatim:\n\n")
	b.WriteString(args["words"])
	if over := b.Len() - promptBytes; over > 0 { // verbatim or not at all
		return "", invalid("words", domain.FieldTooLong, fmt.Sprintf("is, with project, %d bytes too long for a prompt of at most %d; call task_create with owner_words instead", over, promptBytes))
	}
	return b.String(), nil
}

// triage lists the blocked tasks (of one lane when asked) with what each waits for, and the
// choices for each. The last attempt's summary comes with attempts in phase 4 (W3-11a).
func triage(core *ops.Core) func(context.Context, domain.Caller, map[string]string) (string, error) {
	return func(ctx context.Context, c domain.Caller, args map[string]string) (string, error) {
		in := TaskListInput{Status: []string{string(domain.StatusBlocked)}, Limit: triageRows}
		if lane := strings.TrimSpace(args["lane"]); lane != "" {
			in.Lane = []string{lane}
		}
		var page ops.TaskPage
		q, err := listArgs(in)
		if err == nil {
			page, err = core.ListTasks(ctx, c, ops.TaskList{Query: q.Query, Limit: q.Limit, QueryID: q.QueryID})
		}
		if err != nil {
			return "", err
		}
		var b strings.Builder
		b.WriteString("Triage these blocked tasks with the owner. For each, recommend one choice and act on the owner's answer: ")
		b.WriteString("unblock it (task_unblock), reroute it (task_update of lane), split it (task_create with parent_id) or drop it (task_drop).\n\n")
		if len(page.Tasks) == 0 {
			b.WriteString("No task is blocked.\n")
		}
		for _, t := range page.Tasks {
			fmt.Fprintf(&b, "- %s · %s · %s · lane %s · waits for: %s\n", t.Key, t.Title, t.Priority, orNone(t.Lane), orNone(t.BlockedOn))
		}
		if page.More {
			b.WriteString("\nMore are blocked than shown: task_list with status blocked pages through them.\n")
		}
		return clip(b.String()), nil
	}
}

// briefPrompt is the task's brief (C-07) as one user message, rendered within the prompt's 32 KB
// in task_bundle's cut order; the never-cut parts may take it over. It writes nothing (FX-24).
func briefPrompt(core *ops.Core) func(context.Context, domain.Caller, map[string]string) (string, error) {
	return func(ctx context.Context, c domain.Caller, args map[string]string) (string, error) {
		got, err := core.ReadBundle(ctx, c, ops.TaskBundle{Task: args["task"], MaxBytes: promptBytes})
		if err != nil {
			return "", err
		}
		doc, _ := transport.BriefBody(got, domain.SurfaceMCP)
		return doc, nil
	}
}

func orNone(s *string) string {
	if s == nil || *s == "" {
		return "none"
	}
	return *s
}

// clip keeps text within promptBytes, on a rune boundary.
func clip(text string) string {
	if len(text) <= promptBytes {
		return text
	}
	return strings.ToValidUTF8(text[:promptBytes], "")
}
