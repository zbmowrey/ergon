package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// queueTools are the queue and attempt tools (05#7.4, 05#8): queue_claim, queue_peek,
// attempt_start, attempt_heartbeat, attempt_finish and attempt_release. Each answers what REST
// answers.
func queueTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	write := &sdk.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: closedWorld}
	adds := &sdk.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: closedWorld}
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpQueueClaim: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, write, func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, map[string]any, error) {
				c, err := writeCaller(req, args)
				var (
					in     ops.QueueClaim
					format string
					got    ops.ClaimAnswer
				)
				if err == nil {
					in, format, err = transport.DecodeQueueClaim(args)
				}
				if err == nil {
					got, err = core.ClaimTask(ctx, c, in)
				}
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.ClaimJSON(got, format, domain.SurfaceMCP), nil
			})
		},
		ops.OpQueuePeek: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, in ops.QueuePeek) (*sdk.CallToolResult, map[string]any, error) {
				c := caller(req)
				got, err := core.PeekQueue(ctx, c, in)
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.PeekJSON(got), nil
			})
		},
		ops.OpAttemptGet: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, in AttemptGetInput) (*sdk.CallToolResult, map[string]any, error) {
				c := caller(req)
				got, err := core.GetAttempt(ctx, c, in.Attempt)
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.Compact(transport.AttemptGotJSON(got)), nil
			})
		},
		ops.OpAttemptList:      func(s *sdk.Server, e ops.Entry) { addTool(s, e, readOnly(), attemptList(core)) },
		ops.OpAttemptStart:     attemptTool(write, core.StartAttempt, ops.OpAttemptStart),
		ops.OpAttemptHeartbeat: attemptTool(write, core.Heartbeat, ops.OpAttemptHeartbeat),
		ops.OpAttemptRelease: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, write, attemptHandler(transport.DecodeAttemptRelease, core.ReleaseAttempt))
		},
		ops.OpAttemptNudge: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, adds, attemptHandler(transport.DecodeAttemptNudge, core.NudgeAttempt))
		},
		ops.OpAttemptFinish: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, write, attemptHandler(transport.DecodeAttemptFinish, core.FinishAttempt))
		},
		ops.OpAttemptRecordUsage: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, adds, attemptHandler(transport.DecodeAttemptRecordUsage, core.RecordUsage))
		},
	}
}

func attemptTool(ann *sdk.ToolAnnotations, do func(context.Context, domain.Caller, ops.AttemptCall) (ops.AttemptAnswer, error), op string) func(*sdk.Server, ops.Entry) {
	return func(s *sdk.Server, e ops.Entry) {
		addTool(s, e, ann, attemptHandler(func(id string, args map[string]any) (ops.AttemptCall, error) {
			return transport.DecodeAttemptCall(op, id, args)
		}, do))
	}
}

// attemptHandler is an attempt tool: the attempt argument, the rest as REST reads its body.
func attemptHandler[In any](
	decode func(string, map[string]any) (In, error), do func(context.Context, domain.Caller, In) (ops.AttemptAnswer, error),
) handler[map[string]any, map[string]any] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, map[string]any, error) {
		c, err := writeCaller(req, args)
		id, ok := args["attempt"].(string)
		delete(args, "attempt")
		if err == nil && !ok {
			err = invalid("attempt", domain.FieldRequired, "is required: the attempt's id")
		}
		var got ops.AttemptAnswer
		if err == nil {
			var in In
			if in, err = decode(id, args); err == nil {
				got, err = do(ctx, c, in)
			}
		}
		if err != nil {
			return toolError(ctx, c, err), nil, nil
		}
		return nil, transport.AttemptAnswerJSON(got), nil
	}
}

// writeCaller is the caller of a write tool, with the idempotency key taken out of args.
func writeCaller(req *sdk.CallToolRequest, args map[string]any) (domain.Caller, error) {
	c := caller(req)
	_, key, err := rawArgs(args)
	delete(args, argIdempotencyKey)
	c.IdempotencyKey = key
	return c, err
}
