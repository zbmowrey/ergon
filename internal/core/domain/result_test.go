package domain_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckResultNamesEachProblem(t *testing.T) {
	ok := func(r domain.Result) domain.Result {
		if r.Summary == nil {
			r.Summary = new("done")
		}
		return r
	}
	long := strings.Repeat("x", domain.MarkdownMax+1)
	for name, c := range map[string]struct {
		outcome, blockedOn, reason *string
		r                          domain.Result
		field                      string
	}{
		"no outcome":            {r: ok(domain.Result{}), field: "outcome"},
		"an outcome of Ergon's": {outcome: new("expired"), r: ok(domain.Result{}), field: "outcome"},
		"blocked_on with done":  {outcome: new("done"), blockedOn: new("x"), r: ok(domain.Result{}), field: "blocked_on"},
		"no summary":            {outcome: new("done"), field: "summary"},
		"a blank summary":       {outcome: new("done"), r: domain.Result{Summary: new(" ")}, field: "summary"},
		"a summary not UTF-8":   {outcome: new("done"), r: domain.Result{Summary: new("\xff")}, field: "summary"},
		"verified too long":     {outcome: new("done"), r: ok(domain.Result{Verified: &long}), field: "verified"},
		"a blank finding":       {outcome: new("done"), r: ok(domain.Result{Findings: []string{""}}), field: "findings"},
		"a file with no path":   {outcome: new("done"), r: ok(domain.Result{Changed: []domain.ChangedFile{{Path: " "}}}), field: "changed"},
		"a commit of two lines": {outcome: new("done"), r: ok(domain.Result{Commits: []domain.CommitRef{{SHA: "a\nb"}}}), field: "commits"},
		"a reason of two lines": {outcome: new("failed"), reason: new("a\nb"), r: ok(domain.Result{}), field: "reason"},
	} {
		err := domain.CheckResult(c.outcome, c.r, c.blockedOn, c.reason)
		if r, isRefusal := domain.RefusalOf(err); !isRefusal || len(r.Fields) != 1 || r.Fields[0].Field != c.field {
			t.Errorf("%s: %v; want one problem on %s", name, err, c.field)
		}
	}
	if err := domain.CheckResult(new("partial"), ok(domain.Result{Next: new(""), ResultRaw: new("")}), new("the key"), new("why")); err != nil {
		t.Errorf("a partial result: %v", err)
	}
}
