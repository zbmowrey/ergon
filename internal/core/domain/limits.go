package domain

// The limits of 02#18 and 04#11 that are not a field's own (a field's limit is in its row of the
// field table). All provisional and fixed per release; meta.describe states every one (S-08
// criterion 4), and transport and the core enforce them from here.
const (
	// BodyJSONMax, BodyBatchMax and BodyMCPMax are the bytes a request body may hold (API-16, MCP-01).
	BodyJSONMax  int64 = 2 << 20
	BodyBatchMax int64 = 8 << 20
	BodyMCPMax   int64 = 4 << 20
	// RequestSeconds ends a request and rolls it back (04#11); an upload gets UploadSeconds, an MCP
	// tool call ToolSeconds (05#3).
	RequestSeconds = 30
	UploadSeconds  = 120
	ToolSeconds    = 10
	// RateReads, RateWrites and RateUploads are calls a minute per actor, and RateUnauthenticated
	// per client address for calls with no valid token (04#11).
	RateReads           = 600
	RateWrites          = 300
	RateUploads         = 30
	RateUnauthenticated = 60
	// PageDefault and PageMax are a page's items when none or the most are asked for (04#7.1).
	PageDefault = 50
	PageMax     = 200
	// AttachmentsMax, BatchMax, OptionsMax and ParentDepthMax are counts of 02#18 that phase 2 does
	// not reach yet; stated so a client can plan for them.
	AttachmentsMax = 100
	BatchMax       = 50
	OptionsMax     = 8
	ParentDepthMax = 5
)

// Limit is one limit as meta.describe states it: its name, its value, the unit it counts in and
// the rule that sets it.
type Limit struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
	Unit  string `json:"unit"`
	Rule  string `json:"rule"`
}

// The units a limit counts in.
const (
	UnitBytes      = "bytes"
	UnitCharacters = "characters"
	UnitItems      = "items"
	UnitSeconds    = "seconds"
	UnitPerMinute  = "calls per minute"
)

// The rules most limits come from.
const (
	ruleLimits = "02#18"
	ruleAPI    = "04#11"
)

// Limits returns every limit of 02#18 and 04#11, in the docs' order.
func Limits() []Limit {
	return []Limit{
		{"title", TitleMax, UnitCharacters, ruleLimits},
		{"one_line_text", LineMax, UnitCharacters, ruleLimits},
		{"markdown", MarkdownMax, UnitBytes, ruleLimits},
		{"custom", CustomMax, UnitBytes, ruleLimits},
		{"custom_keys", CustomKeysMax, UnitItems, ruleLimits},
		{"tags_per_task", TagsMax, UnitItems, ruleLimits},
		{"tag", TagMax, UnitCharacters, ruleLimits},
		{"attachments_per_task", AttachmentsMax, UnitItems, ruleLimits},
		{"file", FileMax, UnitBytes, "02#18, AT-1"},
		{"tasks_per_batch", BatchMax, UnitItems, ruleLimits},
		{"options_per_question", OptionsMax, UnitItems, ruleLimits},
		{"parent_depth", ParentDepthMax, UnitItems, ruleLimits},
		{"session_context", SessionMax, UnitCharacters, "04#2"},
		{"page_default", PageDefault, UnitItems, "04#7.1"},
		{"page_max", PageMax, UnitItems, "04#7.1"},
		{"body", BodyJSONMax, UnitBytes, ruleAPI},
		{"body_batch", BodyBatchMax, UnitBytes, ruleAPI},
		{"body_mcp", BodyMCPMax, UnitBytes, "05#3"},
		{"request_time", RequestSeconds, UnitSeconds, ruleAPI},
		{"upload_time", UploadSeconds, UnitSeconds, ruleAPI},
		{"tool_time", ToolSeconds, UnitSeconds, "05#3"},
		{"rate_reads", RateReads, UnitPerMinute, ruleAPI},
		{"rate_writes", RateWrites, UnitPerMinute, ruleAPI},
		{"rate_uploads", RateUploads, UnitPerMinute, ruleAPI},
		{"rate_unauthenticated", RateUnauthenticated, UnitPerMinute, ruleAPI},
	}
}
