package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// TS-5 (05#17): each tool, called over HTTP with the SDK's client at both protocol versions,
// returns output valid against its outputSchema and naming nothing it lacks; a refusal is a
// ToolError.
func TestTS5_EveryToolAnswersAsItsSchemaSays(t *testing.T) {
	for _, version := range mcp.Versions {
		t.Run(version, func(t *testing.T) { ts5Walk(t, version) })
	}
}

// ts5Walk calls every tool once at one protocol version, and one refusal.
func ts5Walk(t *testing.T, version string) {
	t.Helper()
	cs := connectAt(t, version)
	created := ts5Call(t, cs, ops.OpTaskCreate, map[string]any{"title": "TS-5", "tags": []string{"ts5"}, "idempotency_key": "k-" + version})
	task, _ := created["task"].(map[string]any)
	called := map[string]bool{ops.OpTaskCreate: true, ops.OpLinkAdd: true, ops.OpLinkRemove: true}
	other, _ := ts5Call(t, cs, ops.OpTaskCreate, map[string]any{"title": "TS-5 other"})["task"].(map[string]any)
	added, _ := ts5Call(t, cs, ops.OpLinkAdd, map[string]any{"from": task["key"], "to": other["key"], "kind": "depends_on", "note": "walk"})["link"].(map[string]any)
	ts5Call(t, cs, ops.OpLinkRemove, map[string]any{"link": added["id"], "reason": "walk"})
	pointer, _ := ts5Call(t, cs, ops.OpAttachmentAdd, map[string]any{"task": task["key"], "kind": "link", "url": "https://example.com/walk", "title": "walk"})["attachment"].(map[string]any)
	ts5Call(t, cs, ops.OpAttachmentGet, map[string]any{"attachment": pointer["id"]})
	ts5Call(t, cs, ops.OpAttachmentUpdate, map[string]any{"attachment": pointer["id"], "title": "walk two", "description": nil, "reason": "walk"})
	ts5Call(t, cs, ops.OpAttachmentRemove, map[string]any{"attachment": pointer["id"], "reason": "walk"})
	stored, _ := ts5Call(t, cs, ops.OpAttachmentUpload, map[string]any{"task": task["key"], "file_name": "walk.txt", "text": "walk"})["attachment"].(map[string]any)
	ts5Call(t, cs, ops.OpAttachmentDownload, map[string]any{"attachment": stored["id"], "offset": 1, "length": 2})
	called[ops.OpAttachmentAdd], called[ops.OpAttachmentGet], called[ops.OpAttachmentUpload], called[ops.OpAttachmentDownload] = true, true, true, true
	called[ops.OpAttachmentUpdate], called[ops.OpAttachmentRemove] = true, true
	for op, args := range map[string]map[string]any{
		ops.OpTaskGet: {"task": task["key"]},
		ops.OpTaskCreateBatch: {"items": []any{
			map[string]any{"local_name": "a", "title": "TS-5 plan"},
			map[string]any{"local_name": "b", "title": "TS-5 step", "parent": "@a", "links": []any{map[string]any{"kind": "depends_on", "to": "@a"}}},
		}},
		ops.OpCommentAdd:     {"task": task["key"], "kind": "next", "body": "walk", "reason": "walk"},
		ops.OpCommentList:    {"task": task["key"], "kinds": []string{"next"}, "limit": 1},
		ops.OpTaskHistory:    {"task": task["id"], "limit": 1},
		ops.OpAttachmentList: {"task": task["key"], "kind": "link", "role": "context", "include_removed": true, "limit": 1},
		ops.OpTaskSearch:     {"q": "walk", "tags": []string{"ts5"}, "limit": 1},
		ops.OpTaskBundle:     {"task": task["key"], "max_bytes": 16384},
		ops.OpFlowSummary:    {"lane": []string{"any"}, "days": 7, "limit": 1},
		ops.OpTaskList:       {"tags": []string{"ts5"}, "order": "age_in_status", "fields": []string{"owner_words", "tags"}, "limit": 1},
		ops.OpTaskUpdate:     {"task": task["key"], "priority": "high", "owner_words": nil, "expected_version": 1}, ops.OpEventList: {"after_seq": 0, "limit": 2}, ops.OpActorList: {}, ops.OpActorMe: {},
		ops.OpLaneList: {"include_archived": true}, ops.OpTagList: {"limit": 1}, ops.OpMetaDescribe: {},
	} {
		ts5Call(t, cs, op, args)
		called[op] = true
	}
	written, _ := ts5Call(t, cs, ops.OpCommentAdd, map[string]any{"task": task["key"], "body": "walk, to edit"})["comment"].(map[string]any)
	ts5Call(t, cs, ops.OpCommentEdit, map[string]any{"comment": written["id"], "body": "walk, edited", "expected_version": 1, "reason": "walk"})
	called[ops.OpCommentEdit] = true
	// Each moves the task's version, so after the map (task_update sends version 1).
	ts5Call(t, cs, ops.OpTaskTag, map[string]any{"task": task["key"], "tags": []string{" Walk"}})
	ts5Call(t, cs, ops.OpTaskUntag, map[string]any{"task": task["key"], "tags": []string{"absent"}})
	ts5Call(t, cs, ops.OpTaskMove, map[string]any{"task": task["key"], "top": "urgent", "expected_version": 3})
	called[ops.OpTaskTag], called[ops.OpTaskUntag], called[ops.OpTaskMove] = true, true, true
	ts5Call(t, cs, ops.OpTaskClose, map[string]any{"task": task["key"], "reason": "walk"})
	ts5Call(t, cs, ops.OpTaskReopen, map[string]any{"task": task["key"], "ready": true})
	called[ops.OpTaskClose], called[ops.OpTaskReopen] = true, true
	waiting, _ := ts5Call(t, cs, ops.OpTaskCreate, map[string]any{"title": "TS-5 approval", "goal": "walk", "lane": "any", "requires_approval": true})["task"].(map[string]any)
	ts5Call(t, cs, ops.OpTaskReady, map[string]any{"task": waiting["key"], "reason": "walk"})
	ts5Call(t, cs, ops.OpTaskDecideApproval, map[string]any{"task": waiting["key"], "decision": "approved", "note": "walk", "expected_version": 2})
	called[ops.OpTaskReady], called[ops.OpTaskDecideApproval] = true, true
	ts5Call(t, cs, ops.OpTaskUnready, map[string]any{"task": waiting["key"], "reason": "walk"})
	ts5Call(t, cs, ops.OpTaskBlock, map[string]any{"task": waiting["key"], "reason": "walk", "reason_code": "no_response", "blocked_on": "walk"})
	ts5Call(t, cs, ops.OpTaskUnblock, map[string]any{"task": waiting["key"]})
	called[ops.OpTaskUnready], called[ops.OpTaskBlock], called[ops.OpTaskUnblock] = true, true, true
	ts5Call(t, cs, ops.OpTaskDrop, map[string]any{"task": other["key"], "resolution": "duplicate", "other_task": task["key"], "reason": "walk", "cascade": true})
	called[ops.OpTaskDrop] = true
	ts5Queue(t, cs, called)
	ts5Questions(t, cs, called)
	for _, part := range []string{"enums", "fields", "limits", "settings", "rules", "tools"} {
		ts5Call(t, cs, ops.OpMetaDescribe, map[string]any{"part": part})
	}
	for _, e := range ops.Catalogue() {
		if _, ok := contract.OperationNamed(e.Name); ok && !called[e.Name] && mcpOffers(e) {
			t.Errorf("TS-5 does not call %s", mcp.ToolName(e.Name))
		}
	}
	res := call(t, cs, "task_get", map[string]any{"task": "ERG-404"})
	if !res.IsError {
		t.Fatal("task_get of no task is not an error")
	}
	holdToolTo(t, "a refusal", contract.ToolError(), res.StructuredContent)
}

// ts5Queue readies a task, peeks, claims it and starts, heartbeats and releases its attempt (W4-01),
// then claims it again and finishes the new attempt (W4-04).
func ts5Queue(t *testing.T, cs *sdk.ClientSession, called map[string]bool) {
	t.Helper()
	claimable, _ := ts5Call(t, cs, ops.OpTaskCreate, map[string]any{"title": "TS-5 claim", "goal": "walk", "lane": "any"})["task"].(map[string]any)
	ts5Call(t, cs, ops.OpTaskReady, map[string]any{"task": claimable["key"], "reason": "walk"})
	ts5Call(t, cs, ops.OpQueuePeek, map[string]any{"lane": "any", "include_accepted": true, "limit": 1})
	claim := map[string]any{"task": claimable["key"], "worker_label": "walk", "model": "walk", "reason": "walk"}
	held, _ := ts5Call(t, cs, ops.OpQueueClaim, claim)["attempt"].(map[string]any)
	ts5Call(t, cs, ops.OpAttemptStart, map[string]any{"attempt": held["id"], "session_ref": "walk", "reason": "walk"})
	ts5Call(t, cs, ops.OpAttemptHeartbeat, map[string]any{"attempt": held["id"], "progress_note": "walk"})
	ts5Call(t, cs, ops.OpAttemptNudge, map[string]any{"attempt": held["id"], "kind": "probe", "note": "walk"})
	ts5Call(t, cs, ops.OpAttemptGet, map[string]any{"attempt": held["id"]})
	ts5Call(t, cs, ops.OpAttemptList, map[string]any{"task": []string{fmt.Sprint(claimable["key"])}, "state": []string{"running"}, "lease_state": []string{"live"}, "limit": 1})
	ts5Call(t, cs, ops.OpAttemptRelease, map[string]any{"attempt": held["id"], "reason": "walk"})
	again, _ := ts5Call(t, cs, ops.OpQueueClaim, map[string]any{"task": claimable["key"], "reason": "walk again"})["attempt"].(map[string]any)
	ts5Call(t, cs, ops.OpAttemptFinish, map[string]any{
		"attempt": again["id"], "outcome": "done", "summary": "walk", "changed": []any{map[string]any{"repo": "ergon", "path": "walk.go", "note": "walk"}},
		"commits": []any{}, "verified": "walk", "findings": []any{"walk"}, "next": "walk", "result_raw": "STATUS: done", "reason": "walk",
	})
	ts5Call(t, cs, ops.OpAttemptRecordUsage, map[string]any{"attempt": again["id"], "input_tokens": 12, "cost_usd": "0.10", "turns": 2, "usage_detail": map[string]any{"walk": true}, "reason": "walk"})
	ts5Call(t, cs, ops.OpActorHold, map[string]any{"actor": "smoke", "reason": "walk"})
	ts5Call(t, cs, ops.OpActorUnhold, map[string]any{"actor": "smoke", "reason": "walk"})
	for _, review := range []string{ops.OpReviewAccept, ops.OpReviewRequestChanges} {
		task, _ := ts5Call(t, cs, ops.OpTaskCreate, map[string]any{"title": "TS-5 review", "goal": "walk", "lane": "any", "review_required": true})["task"].(map[string]any)
		ts5Call(t, cs, ops.OpTaskReady, map[string]any{"task": task["key"], "reason": "walk"})
		attempt, _ := ts5Call(t, cs, ops.OpQueueClaim, map[string]any{"task": task["key"], "reason": "walk review"})["attempt"].(map[string]any)
		ts5Call(t, cs, ops.OpAttemptFinish, map[string]any{"attempt": attempt["id"], "outcome": "done", "summary": "walk", "reason": "walk"})
		ts5Call(t, cs, review, map[string]any{"task": task["key"], "note": "walk"})
		called[review] = true
	}
	for _, op := range []string{ops.OpQueuePeek, ops.OpQueueClaim, ops.OpAttemptStart, ops.OpAttemptHeartbeat, ops.OpAttemptRelease, ops.OpAttemptNudge, ops.OpAttemptFinish, ops.OpAttemptGet, ops.OpAttemptList, ops.OpAttemptRecordUsage, ops.OpActorHold, ops.OpActorUnhold} {
		called[op] = true
	}
}

// ts5Questions asks a question on a new task, lists it, answers it, then asks another and withdraws it (W4-06).
func ts5Questions(t *testing.T, cs *sdk.ClientSession, called map[string]bool) {
	t.Helper()
	asked, _ := ts5Call(t, cs, ops.OpTaskCreate, map[string]any{"title": "TS-5 question"})["task"].(map[string]any)
	ask := map[string]any{"task": asked["key"], "body": "walk?", "options": []any{map[string]any{"key": "a", "label": "A", "detail": "walk"}}, "recommendation": "a", "reason": "walk"}
	first, _ := ts5Call(t, cs, ops.OpQuestionAsk, ask)["question"].(map[string]any)
	ts5Call(t, cs, ops.OpQuestionList, map[string]any{"state": []string{"open"}, "task": []any{asked["key"]}, "blocking": true, "limit": 1})
	ts5Call(t, cs, ops.OpQuestionAnswer, map[string]any{"question": first["key"], "answer": "walk", "chosen_option": "a", "reason": "walk"})
	ask["blocking"] = false
	second, _ := ts5Call(t, cs, ops.OpQuestionAsk, ask)["question"].(map[string]any)
	ts5Call(t, cs, ops.OpQuestionWithdraw, map[string]any{"question": second["id"], "note": "walk", "reason": "walk"})
	for _, op := range []string{ops.OpQuestionAsk, ops.OpQuestionList, ops.OpQuestionAnswer, ops.OpQuestionWithdraw} {
		called[op] = true
	}
}

// ts5Call calls an operation's tool and holds its result to the tool's output schema.
func ts5Call(t *testing.T, cs *sdk.ClientSession, op string, args map[string]any) map[string]any {
	t.Helper()
	res := call(t, cs, mcp.ToolName(op), args)
	if res.IsError {
		t.Fatalf("%s %v: a tool error: %+v", op, args, res.StructuredContent)
	}
	o, _ := contract.OperationNamed(op)
	return holdToolTo(t, op, o.ToolResult(), res.StructuredContent)
}

func holdToolTo(t *testing.T, what string, s *contract.Schema, content any) map[string]any {
	t.Helper()
	b, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if uerr := json.Unmarshal(b, &doc); uerr != nil {
		t.Fatalf("%s: structured content is not an object: %v", what, uerr)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := rs.Validate(doc); err != nil {
		t.Errorf("%s: %v", what, err)
	}
	if extra := contract.Undeclared(s, doc); len(extra) > 0 {
		t.Errorf("%s: members the schema does not name: %v", what, extra)
	}
	return doc
}

func mcpOffers(e ops.Entry) bool { return slices.Contains(e.Surfaces, domain.SurfaceMCP) }

// connectAt is a client session at one protocol version.
func connectAt(t *testing.T, version string) *sdk.ClientSession {
	t.Helper()
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "ts5", Version: "1"}, nil)
	owner := harness.Token(t, h, domain.OwnerHandle, nil, domain.AllCapabilities()) // decide_approval needs admin
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer{token: owner}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, &sdk.ClientSessionOptions{ProtocolVersion: version})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}
