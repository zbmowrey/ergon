package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// The resources of 05#11 (MCP-15) built so far: conveniences over reads, each answering exactly
// what its read tool answers with default arguments, as application/json. The attachment resource
// comes with attachment_download (W3-05), the open questions with question_list (phase 4); W3-11a.
const (
	uriTasks     = "ergon://tasks/"
	uriTask      = uriTasks + "{task}"
	bundleSuffix = "/bundle"
	uriBundle    = uriTask + bundleSuffix
	uriMeta      = "ergon://meta"
	mimeJSON     = "application/json"
)

func addResources(s *sdk.Server, core *ops.Core, appURL string) {
	s.AddResourceTemplate(&sdk.ResourceTemplate{
		URITemplate: uriTask, Name: "task", MIMEType: mimeJSON,
		Description: "A task's summary view, as task_get with view summary",
	}, readResource(func(ctx context.Context, c domain.Caller, uri string) (any, error) {
		key, ok := taskOf(uri, "")
		if !ok {
			return nil, sdk.ResourceNotFoundError(uri)
		}
		got, err := core.SummarizeTask(ctx, c, key)
		if err != nil {
			return nil, err
		}
		return transport.Compact(transport.TaskSummaryViewJSON(got, appURL)), nil
	}))
	s.AddResourceTemplate(&sdk.ResourceTemplate{
		URITemplate: uriBundle, Name: "task_bundle", MIMEType: mimeJSON,
		Description: "A task's bundle within the default budget, as task_bundle",
	}, readResource(func(ctx context.Context, c domain.Caller, uri string) (any, error) {
		key, ok := taskOf(uri, bundleSuffix)
		if !ok {
			return nil, sdk.ResourceNotFoundError(uri)
		}
		got, err := core.ReadBundle(ctx, c, ops.TaskBundle{Task: key})
		if err != nil {
			return nil, err
		}
		return transport.BundleBody(got, domain.SurfaceMCP), nil
	}))
	s.AddResource(&sdk.Resource{
		URI: uriMeta, Name: "meta", MIMEType: mimeJSON,
		Description: "What is valid, by part and size, as meta_describe with part index",
	}, readResource(func(ctx context.Context, c domain.Caller, _ string) (any, error) {
		return describeMeta(ctx, core, c, "")
	}))
}

// taskOf is the task named by uri, ergon://tasks/{task} followed by suffix.
func taskOf(uri, suffix string) (string, bool) {
	rest, ok := strings.CutPrefix(uri, uriTasks)
	if !ok {
		return "", false
	}
	if rest, ok = strings.CutSuffix(rest, suffix); !ok {
		return "", false
	}
	key, err := url.PathUnescape(rest)
	return key, err == nil && key != "" && !strings.Contains(key, "/")
}

// readResource answers a resource with read's value as one JSON text, or the read's refusal as a
// JSON-RPC error.
func readResource(read func(context.Context, domain.Caller, string) (any, error)) sdk.ResourceHandler {
	return func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		c := callerOf(req.Extra)
		uri := req.Params.URI
		v, err := read(ctx, c, uri)
		if err != nil {
			return nil, rpcError(ctx, c, uri, err)
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, errors.Join(errors.New("mcp: a resource did not encode"), err)
		}
		res := &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: uri, MIMEType: mimeJSON, Text: string(b)}}}
		res.CacheScope = scopePrivate
		return res, nil
	}
}

// rpcError answers err outside a tool call, where there is no tool result to carry a ToolError
// (resources and prompts, 05#11, 05#12): not_found on a resource is the protocol's "Resource not
// found"; another refusal is invalid params with the ToolError as its data, so the code and
// details are the tools' (MCP-09); anything else is an internal error.
func rpcError(ctx context.Context, c domain.Caller, uri string, err error) error {
	if wire, ok := errors.AsType[*jsonrpc.Error](err); ok {
		return wire
	}
	te := toolErrorOf(ctx, c, err)
	if te.Code == string(domain.CodeNotFound) && uri != "" {
		return sdk.ResourceNotFoundError(uri)
	}
	code := int64(jsonrpc.CodeInvalidParams)
	if _, refused := domain.RefusalOf(err); !refused {
		code = jsonrpc.CodeInternalError
	}
	data, merr := json.Marshal(te)
	if merr != nil {
		data = nil
	}
	return &jsonrpc.Error{Code: code, Message: te.Code + ": " + te.Message, Data: data}
}
