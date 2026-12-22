package contract

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Run is a scheduled run (domain model section 22).
func Run() *Schema {
	return object("A scheduled run as its scheduler last reported it (domain model section 22). Not a task or an attempt.",
		req("id", id()), req("reporter", id()), req("source", str()), req("run_id", str()), req("seq", integer()), req("job", str()),
		maybe("title", str()), maybe("model", str()), req("state", enumOf("run_state")), req("started_at", when()), maybe("ended_at", when()),
		req("observed_at", described(when(), "The scheduler's clock when it saw this.")), maybe("outcome", str()),
		req("first_reported_at", when()), req("last_reported_at", described(when(), "Ergon's clock at the last applied report.")))
}

func runReportOp() Operation {
	return Operation{Name: ops.OpRunReport, args: []member{
		req("source", described(str(), "The scheduler's instance, a slug that stays the same across restarts.")),
		req("run_id", described(str(), "The run's stable id in the source: at most 200 printable ASCII characters, no spaces.")),
		req("seq", described(integer(), "From 1, higher with every new report of the run; the same when a report is sent again.")),
		req("job", described(str(), "The job's name, at most 200 characters; never changes for a run.")),
		opt("title", nullable(str())), opt("model", nullable(str())), req("state", enumOf("run_state")),
		req("started_at", described(when(), "Never changes for a run.")),
		opt("ended_at", described(nullable(when()), "Required once the state is an end, null before.")),
		req("observed_at", described(when(), "The scheduler's clock when it saw what this report says.")),
		opt("outcome", described(nullable(str()), "One line, at most 500 characters.")),
		opt("reason", nullable(described(str(), "Checked but not kept: a run's events hold no free text (RU-7)."))),
	}, Result: object("The run as it now stands and what became of the report.",
		req("verdict", described(oneOfWords("applied", "duplicate", "stale", "ended"), "Only applied changed the run; send none of them again.")),
		req("run", Run())), Status: http.StatusOK, Upsert: true}
}

func runListOp() Operation {
	answer := object("A page of runs, newest start first, with how old the news is.",
		req("items", listOf(Run())), maybe("next_cursor", str()), req("as_of", described(when(), "Ergon's clock at the read.")),
		maybe("last_report_at", when()), maybe("last_report_age_seconds", integer()))
	return Operation{Name: ops.OpRunList, args: append([]member{
		opt("source", described(str(), "Only this source's runs; the last report is then this source's too.")),
		opt("state", described(listOf(enumOf("run_state")), "Only runs in these states.")),
		opt("ended_from", described(when(), "Only runs that ended at or after this time.")),
		opt("ended_before", described(when(), "Only runs that ended before this time.")),
	}, page()...), Result: answer, Status: http.StatusOK}
}
