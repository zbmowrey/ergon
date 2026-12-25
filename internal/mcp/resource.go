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
// what its read tool answers with default arguments, as application/json; a file's resource is
// its bytes, as attachment_download carries them.
const (
	uriTasks     = "ergon://tasks/"
	uriTask      = uriTasks + "{task}"
	bundleSuffix = "/bundle"
	uriBundle    = uriTask + bundleSuffix
	uriQuestions = "ergon://questions/open"
	uriMeta      = "ergon://meta"
	mimeJSON     = "application/json"
)

func addResources(s *sdk.Server, core *ops.Core, appURL string) {
	s.AddResourceTemplate(&sdk.ResourceTemplate{
		URITemplate: uriTask, Name: argTask, MIMEType: mimeJSON,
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
	s.AddResourceTemplate(&sdk.ResourceTemplate{
		URITemplate: uriAttachments + "{id}", Name: "attachment",
		Description: "A file's bytes, as attachment_download with no offset: text up to 256 KB, other bytes up to 1 MB",
	}, func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		c, uri := callerOf(req.Extra), req.Params.URI
		_, contents, err := fetchFile(ctx, core, c, AttachmentDownloadInput{Attachment: strings.TrimPrefix(uri, uriAttachments)})
		if err != nil {
			return nil, rpcError(ctx, c, uri, err)
		}
		contents.URI = uri
		res := &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{contents}}
		res.CacheScope = scopePrivate
		return res, nil
	})
	s.AddResource(&sdk.Resource{
		URI: uriQuestions, Name: "open_questions", MIMEType: mimeJSON,
		Description: "The open questions, oldest first, as question_list with no filter",
	}, readResource(func(ctx context.Context, c domain.Caller, _ string) (any, error) {
		page, err := core.ListQuestions(ctx, c, ops.QuestionList{})
		if err != nil {
			return nil, err
		}
		return transport.QuestionPageJSON(page), nil
	}))
	s.AddResource(&sdk.Resource{
		URI: uriMeta, Name: "meta", MIMEType: mimeJSON,
		Description: "What is valid, by part and size, as meta_describe with part index",
	}, readResource(func(ctx context.Context, c domain.Caller, _ string) (any, error) {
		return describeMeta(ctx, core, c, "")
	}))
}

// taskOf is the task named by uri, which the SDK matched to ergon://tasks/{task} followed by
// suffix; a name that unescapes to one with a slash names no task.
func taskOf(uri, suffix string) (string, bool) {
	key, err := url.PathUnescape(strings.TrimSuffix(strings.TrimPrefix(uri, uriTasks), suffix))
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
		b, _ := json.Marshal(v) //nolint:errchkjson // the read tools' answers, which their tools encode the same way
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
	data, _ := json.Marshal(te) //nolint:errchkjson // a ToolError always encodes
	return &jsonrpc.Error{Code: code, Message: te.Code + ": " + te.Message, Data: data}
}
