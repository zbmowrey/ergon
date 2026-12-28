package mcp_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/mcp"
)

// S-07 criterion 1 on MCP: every named refusal is a tool error carrying the same code, retryable
// as 05#13 says, with the details its code carries.
func TestS07_AC1_EveryRefusalIsAToolErrorWithItsCode(t *testing.T) {
	for _, c := range domain.Codes() {
		ref := &domain.RefusalError{
			Code: c, Detail: "d", Capability: domain.CapAdmin, Entity: domain.EntityTask, Version: 4,
			Status: domain.StatusReady, Allowed: []string{"task.unready"}, Missing: []string{"lane"}, Limit: "title", Max: 200,
		}
		res := mcp.ToolErrorOf(context.Background(), domain.Caller{RequestID: "r"}, ref)
		var te mcp.ToolError
		remarshal(t, res.StructuredContent, &te)
		retry, _ := mcp.Retryable(c)
		if !res.IsError || te.Code != string(c) || te.Retryable != retry || te.Message != "d" {
			t.Errorf("%s: %+v", c, te)
		}
	}
	res := mcp.ToolErrorOf(context.Background(), domain.Caller{}, &domain.RefusalError{
		Code: domain.CodeInvalidTransition, Status: domain.StatusReady, Allowed: []string{"task.unready"},
	})
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	if allowed, _ := te.Details["allowed"].([]any); len(allowed) != 1 || allowed[0] != "task_unready" {
		t.Errorf("invalid_transition names the allowed tools: %v", te.Details)
	}
	res = mcp.ToolErrorOf(context.Background(), domain.Caller{}, &domain.RefusalError{Code: "made_up"})
	if remarshal(t, res.StructuredContent, &te); te.Code != "internal" {
		t.Errorf("an unmapped code is answered as %s, want internal", te.Code)
	}
}

func TestStaleDecisionCannotBeRetried(t *testing.T) {
	ref := &domain.RefusalError{Code: domain.CodeVersionConflict, Detail: "Review again"}
	res := mcp.ToolErrorOf(context.Background(), domain.Caller{}, ref)
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	if !res.IsError || te.Code != "version_conflict" || te.Retryable || len(te.Details) != 0 {
		t.Errorf("stale decision: %+v", te)
	}
}
