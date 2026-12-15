package contract

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// flowSummaryOp is flow.summary's contract (04#7, 05#7, 07#10): the same answer on REST and MCP.
func flowSummaryOp() Operation {
	list := func(name, about string) member { return opt(name, described(listOf(str()), about)) }
	return Operation{Name: ops.OpFlowSummary, args: []member{
		list("status", "Only open tasks in these statuses."), list("lane", "Only tasks in these lanes."),
		list("project", "Only tasks of these projects."), list("priority", "Only tasks of these priorities."),
		opt("limit", described(integer(), "Tasks that need attention to list: 50 at most; REST gives 50 and MCP 20 when left out.")),
		opt("days", described(integer(), "A period of this many days (1 to 366) adds its flow numbers; none when left out.")),
		opt("from", described(str(), "The period's first day, such as 2026-12-01; it ends today when left out.")),
	}, Result: FlowSummary(), Status: http.StatusOK}
}

// FlowSummary is flow.summary's answer (07#10).
func FlowSummary() *Schema {
	counts := mapOf(integer())
	stat := object("One number's median and 85th percentile in seconds, by nearest rank; null when too few (O-20).",
		req("n", integer()), req("too_few", boolean()), maybe("median_seconds", integer()), maybe("p85_seconds", integer()))
	threshold := object("A status's thresholds in use (AG-4).", req("slow_seconds", integer()), req("stuck_seconds", integer()),
		req("default_slow", described(boolean(), "The slow threshold is the fixed default: too few completed stays (AG-2).")))
	period := object("The period's flow numbers over leaf tasks (07#10).",
		req("first_day", str()), req("days", integer()), req("done", integer()), req("dropped", integer()), req("closed_without_attempt", integer()),
		req("done_per_day", listOf(integer())), req("wip_per_day", listOf(integer())), req("lead", stat), req("cycle", stat), req("wait", stat),
		req("time_in_status", mapOf(stat)), req("wip_now", counts), req("active_wip", integer()))
	return object("The open tasks counted, those that need attention, and with days the period's flow numbers.",
		req("by_status", counts), req("by_lane", mapOf(counts)), req("by_group", counts), req("by_flag", counts),
		req("slow", integer()), req("stuck", integer()), req("waiting_on_owner", integer()),
		req("attention", described(listOf(attentionRow()), "Stuck first, then the longest in their status.")),
		req("thresholds", mapOf(threshold)), maybe("period", period))
}

// attentionRow is a task that needs attention: who it is, where it stands, and its flags.
func attentionRow() *Schema {
	return withFlags(object("A task that needs attention.", req("id", id()), req("key", str()), req("title", str()),
		req("status", enumOf("status")), maybe("lane", str()), req("status_changed_at", when())))
}
