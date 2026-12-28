package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Route is a REST route of an operation: the REST adapter's table (PL-7: it adds only its routes).
type Route struct{ Op, Method, Path string }

// kv is one member of an ordered JSON object; doc is an object whose members keep their order,
// so the generated file reads in the order the document is written.
type kv struct {
	k string
	v any
}

type doc []kv

// MarshalJSON writes the members in order.
func (d doc) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range d {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(m.k) //nolint:errchkjson // a string always encodes
		v, err := json.Marshal(m.v)
		if err != nil {
			return nil, err
		}
		b.Write(append(append(k, ':'), v...))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// resultNames names each operation's REST answer among the components; operations that answer
// the same row share its name.
func resultNames() map[string]string {
	const task, attachment, attemptAnswer, question, actor = "Task", "Attachment", "AttemptAnswer", "Question", "Actor"
	return map[string]string{
		ops.OpTaskCreate: "TaskCreated", ops.OpTaskCreateBatch: "TaskBatchCreated", ops.OpTaskUpdate: task, ops.OpTaskTag: task, ops.OpTaskUntag: task, ops.OpTaskReady: task, ops.OpTaskDecideApproval: task, ops.OpTaskUnready: task, ops.OpTaskBlock: task, ops.OpTaskUnblock: task, ops.OpTaskClose: task, ops.OpReviewAccept: task, ops.OpReviewRequestChanges: task, ops.OpTaskReopen: task, ops.OpTaskDrop: "DropResult", ops.OpTaskDelete: task, ops.OpTaskRestore: task, ops.OpTaskMove: task, ops.OpTaskGet: "TaskGot", ops.OpTaskList: "TaskPage", ops.OpTaskSearch: "SearchHits", ops.OpTaskBundle: "Bundle", ops.OpTaskHistory: "EventPage", ops.OpEventList: "EventPage",
		ops.OpLinkAdd: "Link", ops.OpLinkRemove: "Link",
		ops.OpActorSave: actor, ops.OpActorDisable: actor, ops.OpActorList: "ActorList", ops.OpActorMe: "ActorMe",
		ops.OpLaneSave: "Lane", ops.OpLaneArchive: "Lane", ops.OpLaneList: "LaneList", ops.OpTagUpdate: "Tag",
		ops.OpAttachmentAdd: attachment, ops.OpCommentAdd: "Comment", ops.OpCommentEdit: "Comment", ops.OpCommentList: "CommentPage", ops.OpAttachmentList: "AttachmentPage", ops.OpAttachmentUpload: attachment, ops.OpAttachmentUpdate: attachment, ops.OpAttachmentRemove: attachment, ops.OpAttachmentGet: attachment, ops.OpTagList: "TagPage", ops.OpSettingSet: "Setting", ops.OpMetaDescribe: "Meta",
		ops.OpCredentialIssue: "Credential", ops.OpCredentialList: "CredentialList", ops.OpCredentialRevoke: "Credential", ops.OpAdminRedact: "Redaction", ops.OpViewList: "ViewList", ops.OpViewSave: "View", ops.OpRunReport: "RunReported", ops.OpRunList: "RunPage",
		ops.OpQueueClaim: "Claim", ops.OpQueuePeek: "Peek", ops.OpAttemptStart: attemptAnswer, ops.OpAttemptHeartbeat: attemptAnswer, ops.OpAttemptRelease: attemptAnswer, ops.OpAttemptNudge: attemptAnswer,
		ops.OpAttemptFinish: "AttemptFinished", ops.OpAttemptRecordUsage: "AttemptRecorded", ops.OpActorHold: actor, ops.OpActorUnhold: actor,
		ops.OpAttemptGet: "AttemptGot", ops.OpAttemptList: "AttemptPage",
		ops.OpQuestionAsk: question, ops.OpQuestionAnswer: question, ops.OpQuestionWithdraw: question, ops.OpQuestionList: "QuestionPage", ops.OpFlowSummary: "FlowSummary",
	}
}

// pascal is an operation's name as a component name: actor.save is ActorSave.
func pascal(op string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(op, func(r rune) bool { return r == '.' || r == '_' }) {
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

// Member names the document repeats.
const (
	keyName     = "name"
	keyTags     = "tags"
	keyRequired = "required"
	keyBearer   = "bearer"
	keyContent  = "content"
	keyDesc     = "description"
	keySchema   = "schema"
	keyAnswers  = "responses"
)

var pathParam = regexp.MustCompile(`\{([a-z_]+)\}`)

// OpenAPI is the REST contract (04#12), generated from the catalogue, the contract's schemas and
// the routes: one path per route, operationId the catalogue's name, x-ergon-capability what it
// needs. CI regenerates it and fails on any difference with the committed file (G8).
func OpenAPI(routes []Route) ([]byte, error) {
	schemas := map[string]*Schema{"Problem": Problem()}
	paths := map[string]doc{}
	for _, rt := range routes {
		o, ok := OperationNamed(rt.Op)
		e, inCatalogue := ops.EntryNamed(rt.Op)
		if !ok || !inCatalogue {
			return nil, errors.New("contract: route " + rt.Method + " " + rt.Path + " names no stated operation " + rt.Op)
		}
		name := resultNames()[o.Name]
		if prev, seen := schemas[name]; !o.Bytes && seen && !sameSchema(prev, o.Result) {
			return nil, errors.New("contract: two answers named " + name + " differ")
		}
		if !o.Bytes { // the bytes themselves are no component
			schemas[name] = o.Result
		}
		item, err := operation(rt, o, e, name, schemas)
		if err != nil {
			return nil, err
		}
		paths[rt.Path] = append(paths[rt.Path], kv{strings.ToLower(rt.Method), item})
	}
	paths["/openapi.yaml"] = doc{{"get", doc{
		{"operationId", "contract.get"},
		{"summary", "This document. No token needed"},
		{keyTags, []string{"contract"}},
		{"x-ergon-not-an-operation", true},
		{"security", []any{}},
		{keyAnswers, doc{{"200", doc{{keyDesc, "OpenAPI 3.1 YAML"}, {keyContent, doc{{"application/yaml", doc{{keySchema, str()}}}}}}}}},
	}}}
	return render(doc{
		{"openapi", "3.1.0"},
		{"info", doc{
			{"title", "Ergon REST API"},
			{"version", ops.APIVersion},
			{keyDesc, "Generated from the catalogue (PL-7). A client must ignore answer fields it does not know (API-17)."},
			{"license", doc{{keyName, "MIT"}, {"identifier", "MIT"}}},
		}},
		{"servers", []any{doc{{"url", "/api/v1"}}}},
		{"security", []any{doc{{keyBearer, []string{}}}}},
		{"paths", sorted(paths)},
		{"components", components(schemas)},
	})
}

// operation is one route's operation object.
func operation(rt Route, o Operation, e ops.Entry, result string, schemas map[string]*Schema) (doc, error) {
	args := o.Args(domain.SurfaceAPI)
	inPath := map[string]bool{}
	params := []any{}
	if e.Kind == ops.KindWrite {
		params = append(params, ref("parameters", "IdempotencyKey"))
	}
	params = append(params, ref("parameters", "SessionRef"), ref("parameters", "WorkerLabel"))
	for _, m := range pathParam.FindAllStringSubmatch(rt.Path, -1) {
		s, ok := args.Properties[m[1]]
		if !ok {
			return nil, errors.New("contract: " + rt.Path + " names {" + m[1] + "}, which " + o.Name + " does not take")
		}
		inPath[m[1]] = true
		params = append(params, doc{{keyName, m[1]}, {"in", "path"}, {keyRequired, true}, {keySchema, s}})
	}
	rest := &Schema{Type: typeObject, Properties: map[string]*Schema{}, AdditionalProperties: args.AdditionalProperties}
	for _, name := range args.PropertyOrder {
		if inPath[name] {
			continue
		}
		if rt.Method == http.MethodGet || rt.Method == http.MethodDelete || o.Raw { // a DELETE has no body (04#6.1); a raw one is the file (04#9)
			params = append(params, doc{{keyName, name}, {"in", "query"}, {keyRequired, slices.Contains(args.Required, name)}, {keySchema, args.Properties[name]}})
			continue
		}
		rest.Properties[name] = args.Properties[name]
		rest.PropertyOrder = append(rest.PropertyOrder, name)
		if slices.Contains(args.Required, name) {
			rest.Required = append(rest.Required, name)
		}
	}
	tag, _, _ := strings.Cut(o.Name, ".")
	item := doc{
		{"operationId", o.Name},
		{"summary", e.Summary},
		{keyTags, []string{tag}},
		{"x-ergon-capability", capabilities(e)},
		{"parameters", params},
	}
	if o.Raw {
		item = append(item, kv{"requestBody", doc{
			{keyRequired, true},
			{keyContent, doc{{"application/octet-stream", doc{{keySchema, &Schema{Type: typeString, Format: "binary"}}}}}},
		}})
	} else if rt.Method != http.MethodGet && rt.Method != http.MethodDelete {
		body := pascal(o.Name)
		schemas[body] = rest
		item = append(item, kv{"requestBody", doc{
			{keyRequired, len(rest.Required) > 0},
			{keyContent, doc{{"application/json", doc{{keySchema, ref("schemas", body)}}}}},
		}})
	}
	return append(item, kv{keyAnswers, responses(rt, o, e, result)}), nil
}

// responses is an operation's answers: its success (201 for a new row of an upsert too) and the
// problems it can return (04#10).
func responses(rt Route, o Operation, e ops.Entry, result string) doc {
	content := doc{{"application/json", doc{{keySchema, ref("schemas", result)}}}}
	if o.Bytes {
		content = doc{{"application/octet-stream", doc{{keySchema, o.Result}}}}
	}
	if o.Markdown {
		content = append(content, kv{"text/markdown", doc{{keySchema, described(str(), "The Markdown brief (format=brief).")}}})
	}
	ok := doc{{keyDesc, "Success"}, {keyContent, content}}
	out := doc{{strconv.Itoa(o.Status), ok}}
	if o.Upsert {
		out = append(out, kv{"201", ok})
	}
	codes := []string{"400", "401", "403"}
	if strings.Contains(rt.Path, "{") {
		codes = append(codes, "404")
	}
	if o.Markdown {
		codes = append(codes, "406")
	}
	if e.Kind == ops.KindWrite {
		codes = append(codes, "409")
	}
	if rt.Method != http.MethodGet && rt.Method != http.MethodDelete {
		codes = append(codes, "413", "415")
	}
	if o.versioned() || e.Name == ops.OpQuestionAnswer {
		codes = append(codes, "428")
	}
	codes = append(codes, "422", "429", "503")
	for _, c := range codes {
		out = append(out, kv{c, ref(keyAnswers, problemNames()[c])})
	}
	return append(out, kv{"default", ref(keyAnswers, "Internal")})
}

func problemNames() map[string]string {
	return map[string]string{
		"400": "BadRequest", "401": "Unauthenticated", "403": "Forbidden", "404": "NotFound", "406": "NotAcceptable", "409": "Conflict",
		"413": "ContentTooLarge", "415": "UnsupportedMediaType", "422": "Unprocessable", "428": "PreconditionRequired", "429": "TooManyRequests",
		"503": "Unavailable", "default": "Internal",
	}
}

func ref(kind, name string) doc { return doc{{"$ref", "#/components/" + kind + "/" + name}} }

// components holds the shared parameters, problem answers and schemas.
func components(schemas map[string]*Schema) doc {
	problemJSON := doc{{"application/problem+json", doc{{keySchema, ref("schemas", "Problem")}}}}
	retry := doc{{"Retry-After", doc{{keySchema, integer()}}}}
	answers := doc{}
	for _, a := range []struct {
		name, codes string
		headers     doc
	}{
		{"BadRequest", "invalid_parameter, idempotency_key_required", nil},
		{"Unauthenticated", "unauthenticated", doc{{"WWW-Authenticate", doc{{keySchema, str()}}}}},
		{"Forbidden", "forbidden (names the capability)", nil},
		{"NotFound", "not_found", nil},
		{"NotAcceptable", "not_acceptable: the Accept header excludes the format asked for", nil},
		{"Conflict", "the conflicts of 04-api.md section 10, such as version_conflict and idempotency_in_progress", nil},
		{"ContentTooLarge", "limit_exceeded for a body or a file", nil},
		{"UnsupportedMediaType", "unsupported_media_type", nil},
		{"Unprocessable", "validation_failed, field_not_writable, idempotency_conflict, evidence_required, cycle, limit_exceeded", nil},
		{"PreconditionRequired", "version_required: send expected_version (04-api.md section 5)", nil},
		{"TooManyRequests", "rate_limited", retry},
		{"Unavailable", "unavailable: retry with the same Idempotency-Key", retry},
		{"Internal", "internal: retry with the same Idempotency-Key, or report the request id", nil},
	} {
		d := doc{{keyDesc, a.codes}, {keyContent, problemJSON}}
		if a.headers != nil {
			d = append(d, kv{"headers", a.headers})
		}
		answers = append(answers, kv{a.name, d})
	}
	header := func(name, about string, s *Schema, required bool) doc {
		return doc{{keyName, name}, {"in", "header"}, {keyRequired, required}, {keySchema, s}, {keyDesc, about}}
	}
	session := &Schema{Type: typeString, MaxLength: new(domain.SessionMax)}
	return doc{
		{"securitySchemes", doc{{keyBearer, doc{
			{"type", "http"},
			{"scheme", keyBearer},
			{keyDesc, "An Ergon token (04-api.md section 3); its scopes are capabilities, and x-ergon-capability names what each operation needs."},
		}}}},
		{"parameters", doc{
			{"IdempotencyKey", header("Idempotency-Key", "Required on every write (IK-1): a fresh key for each write, reused only to retry it (04-api.md section 4).",
				&Schema{Type: typeString, MinLength: new(1), MaxLength: new(200)}, true)},
			{"SessionRef", header("Ergon-Session-Ref", "The caller's session, recorded on every event (C-16).", session, false)},
			{"WorkerLabel", header("Ergon-Worker-Label", "The worker's label, recorded on every event (C-16).", session, false)},
		}},
		{keyAnswers, answers},
		{"schemas", sorted(schemas)},
	}
}

func sameSchema(a, b *Schema) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

// sorted is m as an ordered object by key, so the file does not move when a map's order does.
func sorted[T any](m map[string]T) doc {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make(doc, 0, len(keys))
	for _, k := range keys {
		out = append(out, kv{k, m[k]})
	}
	return out
}

// render writes d as YAML in block style, in d's order: JSON is YAML, so the JSON form is read
// as a YAML tree, its flow and quoting styles are cleared and the tree is written out again.
func render(d doc) ([]byte, error) {
	j, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(j, &root); err != nil {
		return nil, err
	}
	plain(&root)
	var out bytes.Buffer
	out.WriteString("# Generated from Ergon's catalogue by internal/transport/contract (PL-7). Do not edit: run just contract.\n")
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&root); err != nil {
		return nil, err
	}
	return out.Bytes(), enc.Close()
}

// plain sets block style, but a list of scalars and a lone $ref on one line, as in [a, b].
func plain(n *yaml.Node) {
	n.Style = 0
	leaf, width := len(n.Content) > 0, 0
	for _, c := range n.Content {
		plain(c)
		leaf, width = leaf && c.Kind == yaml.ScalarNode, width+len(c.Value)+2
	}
	leaf = leaf && width <= 100 // yamllint's line length (160) with room for the key and indent
	if leaf && (n.Kind == yaml.SequenceNode || n.Kind == yaml.MappingNode && n.Content[0].Value == "$ref") {
		n.Style = yaml.FlowStyle
	}
}

// capabilities are the capabilities that let a call of e through step 2: what it needs, and its
// Also (comment.add: consume, on a task the caller holds).
func capabilities(e ops.Entry) []string {
	if e.Also == "" {
		return []string{string(e.Needs)}
	}
	return []string{string(e.Needs), string(e.Also)}
}
