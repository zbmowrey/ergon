package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// QuestionWritten is a question write's result (05#7): the question by id, key and state, and its
// task (a write answers its TaskRef, 05#6; question_list reads the rest).
type QuestionWritten struct {
	Question QuestionRef `json:"question"`
	Task     TaskRef     `json:"task"`
}

// QuestionRef is a question's identity and where it stands.
type QuestionRef struct {
	ID             string `json:"id"`
	Key            string `json:"key"`
	State          string `json:"state"`
	AnswerRevision int64  `json:"answer_revision"`
}

// QuestionListInput is question_list's arguments (05#7).
type QuestionListInput struct {
	State    []string `json:"state,omitempty"`
	Task     []string `json:"task,omitempty"`
	Blocking *bool    `json:"blocking,omitempty"`
	Limit    int      `json:"limit,omitempty"`
	Cursor   string   `json:"cursor,omitempty"`
}

// questionTools are question_ask, question_answer, question_withdraw and question_list (05#7,
// W4-06). Each answers what REST answers.
func questionTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	ask := &sdk.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: closedWorld}
	closes := &sdk.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: closedWorld}
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpQuestionAsk: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, ask, questionWrite("task", "the task's id or key", transport.DecodeQuestionAsk, core.AskQuestion))
		},
		ops.OpQuestionAnswer: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, closes, questionWrite("question", "the question's id or key", transport.DecodeQuestionAnswer, core.AnswerQuestion))
		},
		ops.OpQuestionWithdraw: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, closes, questionWrite("question", "the question's id or key", transport.DecodeQuestionWithdraw, core.WithdrawQuestion))
		},
		ops.OpQuestionList: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, in QuestionListInput) (*sdk.CallToolResult, map[string]any, error) {
				c := caller(req)
				page, err := core.ListQuestions(ctx, c, ops.QuestionList{States: in.State, Tasks: in.Task, Blocking: in.Blocking, Cursor: in.Cursor, Limit: in.Limit})
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.QuestionPageJSON(page), nil
			})
		},
	}
}

// questionWrite is a question write's handler: the named argument (the task or the question), the
// rest as REST reads its body, on_behalf_of for the caller record.
func questionWrite[In any](
	name, about string, decode func(string, map[string]json.RawMessage) (In, string, error),
	do func(context.Context, domain.Caller, In) (ops.QuestionResult, error),
) handler[map[string]any, QuestionWritten] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, QuestionWritten, error) {
		c := caller(req)
		raw, key, err := rawArgs(args)
		c.IdempotencyKey = key
		ref, ok := args[name].(string)
		delete(raw, name)
		if err == nil && !ok {
			err = invalid(name, domain.FieldRequired, "is required: "+about)
		}
		var in In
		if err == nil {
			in, c.OnBehalfOf, err = decode(ref, raw)
		}
		var got ops.QuestionResult
		if err == nil {
			got, err = do(ctx, c, in)
		}
		if err != nil {
			return toolError(ctx, c, err), QuestionWritten{}, nil
		}
		q := got.Question.Question
		qr := QuestionRef{ID: q.ID.String(), Key: domain.QuestionKey(q.Number), State: string(q.State), AnswerRevision: q.AnswerRevision}
		return nil, QuestionWritten{Question: qr, Task: refOf(got.Task)}, nil
	}
}
