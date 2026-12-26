package mcp_test

import (
	"testing"
)

// S-08 criterion 4 on MCP: meta_describe's index lists the parts with their sizes, and a part is
// the same content REST returns.
func TestS08_AC4_MetaDescribeOverMCP(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	var index struct {
		Parts []struct {
			Part  string `json:"part"`
			Bytes int    `json:"bytes"`
		} `json:"parts"`
	}
	res := call(t, cs, "meta_describe", map[string]any{})
	remarshal(t, res.StructuredContent, &index)
	if res.IsError || len(index.Parts) != 6 || index.Parts[2].Part != "limits" || index.Parts[2].Bytes < 100 {
		t.Fatalf("index: %+v", index)
	}
	var part struct {
		Limits map[string]struct {
			Value int64 `json:"value"`
		} `json:"limits"`
	}
	res = call(t, cs, "meta_describe", map[string]any{"part": "limits"})
	remarshal(t, res.StructuredContent, &part)
	if res.IsError || part.Limits["rate_writes"].Value != 300 || part.Limits["title"].Value != 200 {
		t.Errorf("limits: %+v", part)
	}
	var rest struct {
		Rules []struct {
			ID, Operation string
		} `json:"rules"`
		Tools []struct {
			Name, Operation, Kind, Needs string
		} `json:"tools"`
	}
	remarshal(t, call(t, cs, "meta_describe", map[string]any{"part": "rules"}).StructuredContent, &rest)
	remarshal(t, call(t, cs, "meta_describe", map[string]any{"part": "tools"}).StructuredContent, &rest)
	if len(rest.Rules) == 0 || rest.Rules[0].ID != "T-01" || len(rest.Tools) == 0 || rest.Tools[0] != (struct{ Name, Operation, Kind, Needs string }{
		"task_create", "task.create", "write", "produce",
	}) {
		t.Errorf("rules and tools: %+v", rest)
	}
	if code := toolCode(t, call(t, cs, "meta_describe", map[string]any{"part": "nope"})); code != "validation_failed" {
		t.Errorf("an unknown part: %q", code)
	}
}

// ERG-2287: the settings part gives each setting's upper bound, and leaves it out where there is none.
func TestMetaDescribeGivesTheUpperBoundsOverMCP(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Settings []struct {
			Key string   `json:"key"`
			Max *float64 `json:"max"`
		} `json:"settings"`
	}
	remarshal(t, call(t, cs, "meta_describe", map[string]any{"part": "settings"}).StructuredContent, &set)
	bounds := map[string]*float64{}
	for _, s := range set.Settings {
		bounds[s.Key] = s.Max
	}
	if most := bounds["lease.seconds"]; most == nil || *most != 86400 || bounds["dashboard.refresh_seconds"] != nil {
		t.Errorf("the settings' upper bounds: %+v", set.Settings)
	}
}
