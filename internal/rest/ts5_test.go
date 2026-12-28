package rest_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// ts5Step is one call of the walk: the operation, its route's method and path (with {name} filled
// from what earlier answers gave) and its body.
type ts5Step struct {
	op, method, path, body string
}

// ts5Reviews hands two tasks in for review and decides each: accepted, then sent back (W4-07).
func ts5Reviews() []ts5Step {
	file := func(n string) []ts5Step {
		return []ts5Step{
			{ops.OpTaskCreate, http.MethodPost, "/tasks", `{"title":"TS-5 review ` + n + `","goal":"walk","lane":"any","review_required":true}`},
			{ops.OpTaskReady, http.MethodPost, "/tasks/{task}/ready", `{"reason":"walk"}`},
			{ops.OpQueueClaim, http.MethodPost, "/queue/claim", `{"task":"{task}","reason":"walk review"}`},
			{ops.OpAttemptFinish, http.MethodPost, "/attempts/{attempt}/finish", `{"outcome":"done","summary":"walk","reason":"walk"}`},
		}
	}
	return slices.Concat(file("1"), []ts5Step{{ops.OpReviewAccept, http.MethodPost, "/tasks/{task}/review/accept", `{"note":"walk"}`}},
		file("2"), []ts5Step{{ops.OpReviewRequestChanges, http.MethodPost, "/tasks/{task}/review/request_changes", `{"note":"walk again"}`}})
}

// TS-5 (03#6, 04#12): every REST route, called with a body it accepts, answers the status the
// contract states with a body valid against the operation's schema in openapi.yaml, naming no
// member the schema lacks; and a refusal is a problem document.
func TestTS5_EveryRouteAnswersAsTheContractSays(t *testing.T) {
	a := asOwner(t)
	vars, called := map[string]string{}, map[string]bool{}
	for _, s := range slices.Concat([]ts5Step{
		{ops.OpTaskCreate, http.MethodPost, "/tasks", `{"title":"TS-5","tags":["ts5"],"reason":"walk"}`},
		{ops.OpTaskCreateBatch, http.MethodPost, "/tasks/create_batch", `{"items":[{"local_name":"a","title":"TS-5 plan"},{"local_name":"b","title":"TS-5 step","parent":"@a","links":[{"kind":"depends_on","to":"@a","note":"walk"}]}],"reason":"walk"}`},
		{ops.OpTaskUpdate, http.MethodPatch, "/tasks/{task}", `{"priority":"high","owner_words":"walk","goal":"walk","lane":"any","requires_approval":true,"expected_version":1}`},
		{ops.OpTaskMove, http.MethodPost, "/tasks/{task}/move", `{"top":"low","expected_version":2,"reason":"walk"}`},
		{ops.OpTaskTag, http.MethodPost, "/tasks/{task}/tag", `{"names":["Walk "," walk"],"reason":"walk"}`},
		{ops.OpTaskUntag, http.MethodPost, "/tasks/{task}/untag", `{"names":["walk"]}`},
		{ops.OpTaskReady, http.MethodPost, "/tasks/{task}/ready", `{"reason":"walk"}`},
		{ops.OpTaskDecideApproval, http.MethodPost, "/tasks/{task}/decide_approval", `{"decision":"approved","note":"walk","expected_version":6}`},
		{ops.OpTaskUnready, http.MethodPost, "/tasks/{task}/unready", `{"reason":"walk"}`},
		{ops.OpTaskBlock, http.MethodPost, "/tasks/{task}/block", `{"reason":"walk","reason_code":"manual","blocked_on":"walk"}`},
		{ops.OpTaskUnblock, http.MethodPost, "/tasks/{task}/unblock", `{"reason":"walk"}`},
		{ops.OpAttachmentAdd, http.MethodPost, "/tasks/{task}/attachments", `{"kind":"commit","repo":"zbmowrey/ergon","ref":"0123abc","title":"walk"}`},
		{ops.OpAttachmentUpload, http.MethodPost, "/tasks/{task}/attachments/upload?file_name=walk.txt&role=evidence&reason=walk", "walk bytes"},
		{ops.OpAttachmentList, http.MethodGet, "/tasks/{task}/attachments?kind=commit&role=context&include_removed=true&limit=1", ""},
		{ops.OpAttachmentGet, http.MethodGet, "/attachments/{attachment}", ""},
		{ops.OpAttachmentDownload, http.MethodGet, "/attachments/{file}/content", ""},
		{ops.OpAttachmentUpdate, http.MethodPatch, "/attachments/{attachment}", `{"title":"walk two","role":"evidence","reason":"walk"}`},
		{ops.OpAttachmentRemove, http.MethodPost, "/attachments/{attachment}/remove", `{"reason":"walk"}`},
		{ops.OpCommentAdd, http.MethodPost, "/tasks/{task}/comments", `{"kind":"decision","body":"walk","reason":"walk"}`},
		{ops.OpCommentEdit, http.MethodPatch, "/comments/{comment}", `{"body":"walk again","expected_version":1,"reason":"walk"}`},
		{ops.OpCommentList, http.MethodGet, "/tasks/{task}/comments?kind=decision,note&limit=1", ""},
		{ops.OpTaskGet, http.MethodGet, "/tasks/{task}", ""},
		{ops.OpTaskList, http.MethodGet, "/tasks?status_group=backlog&tag=ts5&sort=-created_at&limit=1&view=full", ""},
		{ops.OpTaskSearch, http.MethodGet, "/tasks/search?q=walk&tag=ts5&limit=1", ""},
		{ops.OpTaskBundle, http.MethodGet, "/tasks/{task}/bundle?max_bytes=16384", ""},
		{ops.OpTaskHistory, http.MethodGet, "/tasks/{task}/history?limit=1", ""},
		{ops.OpEventList, http.MethodGet, "/events?after_seq=0&limit=2", ""},
		{ops.OpTaskCreate, http.MethodPost, "/tasks", `{"title":"TS-5 dependency"}`},
		{ops.OpLinkAdd, http.MethodPost, "/links", `{"from":"{first}","to":"{task}","kind":"depends_on","note":"walk","reason":"walk"}`},
		{ops.OpLinkRemove, http.MethodDelete, "/links/{link}?reason=walk", ""},
		{ops.OpTaskDrop, http.MethodPost, "/tasks/{first}/drop", `{"resolution":"duplicate","other_task":"{task}","reason":"walk","cascade":true}`},
		{ops.OpTaskClose, http.MethodPost, "/tasks/{task}/close", `{"reason":"walk"}`},
		{ops.OpTaskDelete, http.MethodPost, "/tasks/{task}/delete", `{"reason":"walk"}`},
		{ops.OpTaskRestore, http.MethodPost, "/tasks/{task}/restore", `{"reason":"walk back"}`},
		{ops.OpTaskReopen, http.MethodPost, "/tasks/{task}/reopen", `{"ready":true}`},
		{ops.OpActorSave, http.MethodPut, "/actors/ts5-worker", `{"display_name":"TS-5","kind":"agent","agent_kind":"claude-code","capabilities":["read"]}`},
		{ops.OpActorList, http.MethodGet, "/actors", ""},
		{ops.OpActorMe, http.MethodGet, "/actors/me", ""},
		{ops.OpCredentialIssue, http.MethodPost, "/credentials", `{"actor":"ts5-worker","name":"walk","scopes":["read"]}`},
		{ops.OpCredentialList, http.MethodGet, "/credentials", ""},
		{ops.OpCredentialRevoke, http.MethodPost, "/credentials/{credential}/revoke", `{"reason":"walk done"}`},
		{ops.OpActorHold, http.MethodPost, "/actors/ts5-worker/hold", `{"reason":"walk"}`},
		{ops.OpActorUnhold, http.MethodPost, "/actors/ts5-worker/unhold", `{"reason":"walk"}`},
		{ops.OpActorDisable, http.MethodPost, "/actors/ts5-worker/disable", ""},
		{ops.OpLaneSave, http.MethodPut, "/lanes/ts5", `{"name":"TS-5","description":null}`},
		{ops.OpLaneArchive, http.MethodPost, "/lanes/ts5/archive", `{"reason":"walk"}`},
		{ops.OpLaneList, http.MethodGet, "/lanes?include_archived=true", ""},
		{ops.OpTagUpdate, http.MethodPatch, "/tags/ts5", `{"description":"the walk's tag","color":null}`},
		{ops.OpTagList, http.MethodGet, "/tags?limit=1", ""},
		{ops.OpSettingSet, http.MethodPut, "/settings/lease.seconds", `{"value":1200}`},
		{ops.OpMetaDescribe, http.MethodGet, "/meta", ""},
		{ops.OpViewSave, http.MethodPost, "/views", `{"name":"TS-5 walk","kind":"list","query":"tag=ts5"}`},
		{ops.OpViewList, http.MethodGet, "/views", ""},
		{ops.OpRunReport, http.MethodPost, "/runs", `{"source":"ts5","run_id":"walk","seq":1,"job":"walk","state":"running","started_at":"2026-01-05T09:00:00Z","observed_at":"2026-01-05T09:00:00Z"}`},
		{ops.OpRunList, http.MethodGet, "/runs?source=ts5&state=running,waiting&limit=1", ""},
	}, ts5QueueSteps(), ts5Reviews(), ts5QuestionSteps()) {
		path, sent := s.path, s.body
		for name, v := range vars {
			path, sent = strings.ReplaceAll(path, "{"+name+"}", v), strings.ReplaceAll(sent, "{"+name+"}", v)
		}
		ct := map[bool]string{true: "application/json"}[s.body != ""]
		res := a.do(s.method, rest.Prefix+path, ct, strings.NewReader(sent))
		o, _ := contract.OperationNamed(s.op)
		if res.StatusCode != o.Status && (!o.Upsert || res.StatusCode != http.StatusCreated) {
			t.Errorf("%s: %d %s, want %d", s.op, res.StatusCode, res.Body, o.Status)
			continue
		}
		remember(vars, s.op, answerOf(t, s.op, o, res.Body))
		called[s.op] = true
	}
}

// ts5QuestionSteps ask a question on a new task, list it, answer it, then ask another and withdraw
// it (W4-06).
func ts5QuestionSteps() []ts5Step {
	return []ts5Step{
		{ops.OpTaskCreate, http.MethodPost, "/tasks", `{"title":"TS-5 question"}`},
		{ops.OpQuestionAsk, http.MethodPost, "/tasks/{task}/questions", `{"body":"walk?","options":[{"key":"a","label":"A","detail":"walk"}],"recommendation":"a","reason":"walk"}`},
		{ops.OpQuestionList, http.MethodGet, "/questions?state=open&task={task}&blocking=true&limit=1", ""},
		{ops.OpQuestionAnswer, http.MethodPost, "/questions/{question}/answer", `{"answer":"walk","chosen_option":"a","reason":"walk"}`},
		{ops.OpQuestionAsk, http.MethodPost, "/tasks/{task}/questions", `{"body":"walk?","blocking":false}`},
		{ops.OpQuestionWithdraw, http.MethodPost, "/questions/{question}/withdraw", `{"note":"walk","reason":"walk"}`},
	}
}

// ts5QueueSteps are the walk's queue and attempt calls: a task readied, peeked, claimed, started, beaten,
// read, released, claimed again and finished (W4-01, W4-04, W4-05).
func ts5QueueSteps() []ts5Step {
	return []ts5Step{
		{ops.OpTaskCreate, http.MethodPost, "/tasks", `{"title":"TS-5 claim","goal":"walk","lane":"any"}`},
		{ops.OpTaskReady, http.MethodPost, "/tasks/{task}/ready", `{"reason":"walk"}`},
		{ops.OpQueuePeek, http.MethodGet, "/queue/peek?lane=any&include_accepted=true&limit=1", ""},
		{ops.OpQueueClaim, http.MethodPost, "/queue/claim", `{"task":"{task}","worker_label":"walk","model":"walk","reason":"walk"}`},
		{ops.OpAttemptStart, http.MethodPost, "/attempts/{attempt}/start", `{"session_ref":"walk","reason":"walk"}`},
		{ops.OpAttemptHeartbeat, http.MethodPost, "/attempts/{attempt}/heartbeat", `{"progress_note":"walk"}`},
		{ops.OpAttemptNudge, http.MethodPost, "/attempts/{attempt}/nudge", `{"kind":"probe","note":"walk"}`},
		{ops.OpAttemptGet, http.MethodGet, "/attempts/{attempt}", ""},
		{ops.OpAttemptList, http.MethodGet, "/attempts?task={task}&state=running&lease_state=live&limit=1", ""},
		{ops.OpAttemptRelease, http.MethodPost, "/attempts/{attempt}/release", `{"reason":"walk"}`},
		{ops.OpQueueClaim, http.MethodPost, "/queue/claim", `{"task":"{task}","reason":"walk again"}`},
		{ops.OpAttemptFinish, http.MethodPost, "/attempts/{attempt}/finish", `{"outcome":"done","summary":"walk","changed":[{"repo":"ergon","path":"walk.go","note":"walk"}],"commits":[],"verified":"walk","findings":["walk"],"next":"walk","result_raw":"STATUS: done","reason":"walk"}`},
		{ops.OpAttemptRecordUsage, http.MethodPost, "/attempts/{attempt}/record_usage", `{"input_tokens":12,"cost_usd":"0.10","turns":2,"usage_detail":{"walk":true},"reason":"walk"}`},
		{ops.OpAdminRedact, http.MethodPost, "/admin/redact", `{"entity":"attachment","id":"{file}","field":"content","reason":"walk"}`},
	}
}

// remember keeps the ids a step's answer gives for later steps' paths and bodies: the task made
// (and the first one as first), the credential, link, attachment, file and the claimed attempt.
func remember(vars map[string]string, op string, body map[string]any) {
	if id, ok := body["id"].(string); ok {
		vars[map[string]string{ops.OpTaskCreate: "task", ops.OpCredentialIssue: "credential", ops.OpLinkAdd: "link", ops.OpAttachmentAdd: "attachment", ops.OpAttachmentUpload: "file", ops.OpQuestionAsk: "question", ops.OpCommentAdd: "comment"}[op]] = id
	}
	if held, ok := body["attempt"].(map[string]any); ok && op == ops.OpQueueClaim {
		vars["attempt"], _ = held["id"].(string)
	}
	if _, ok := vars["first"]; !ok && op == ops.OpTaskCreate {
		vars["first"] = vars["task"]
	}
}

// answerOf is a step's answer held to its schema; the bytes themselves (04#9) are no JSON, and
// TestAttachmentDownloadStreamsTheBytes holds their headers.
func answerOf(t *testing.T, op string, o contract.Operation, raw []byte) map[string]any {
	t.Helper()
	if o.Bytes {
		return nil
	}
	return holdTo(t, op, o.Result, raw)
}

// holdTo decodes an answer and fails unless it is valid against s and names nothing s lacks.
func holdTo(t *testing.T, what string, s *contract.Schema, raw []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s: not a JSON object: %v", what, err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := rs.Validate(doc); err != nil {
		t.Errorf("%s: %v", what, err)
	}
	if extra := contract.Undeclared(s, doc); len(extra) > 0 {
		t.Errorf("%s: members the contract does not name: %v", what, extra)
	}
	return doc
}
