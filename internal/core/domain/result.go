package domain

import (
	"strings"
	"unicode/utf8"
)

// OpAttemptFinish hands in an attempt's result (02#16.2, T-15 to T-17).
const OpAttemptFinish = "attempt.finish"

// ChangedFile is one file a result says it touched (02#10.2 changed): where, and a note.
type ChangedFile struct {
	Repo *string `json:"repo,omitempty"`
	Path string  `json:"path"`
	Note *string `json:"note,omitempty"`
}

// CommitRef is one commit a result names (02#10.2 commits).
type CommitRef struct {
	Repo  *string `json:"repo,omitempty"`
	SHA   string  `json:"sha"`
	URL   *string `json:"url,omitempty"`
	Title *string `json:"title,omitempty"`
}

// Result is an attempt's result fields (02#10.2), written once by attempt.finish and never edited
// after (R-3). A nil list was not reported; an empty one says "none" (08#7.2).
type Result struct {
	Summary   *string
	Changed   []ChangedFile
	Commits   []CommitRef
	Verified  *string
	Findings  []string
	Next      *string
	ResultRaw *string
}

// The names of the result's fields, as the wire and the events carry them.
const (
	fieldOutcome   = "outcome"
	fieldSummary   = "summary"
	fieldChanged   = "changed"
	fieldCommits   = "commits"
	fieldVerified  = "verified"
	fieldFindings  = "findings"
	fieldNext      = "next"
	fieldResultRaw = "result_raw"
	fieldBlockedOn = "blocked_on"
)

// FinishOutcomes are the outcomes a holder may hand in (02#16.2): the others are Ergon's.
func FinishOutcomes() []AttemptOutcome {
	return []AttemptOutcome{OutcomeDone, OutcomePartial, OutcomeBlocked, OutcomeFailed}
}

// CheckResult is the pure validation of a finish (C-09 criterion 3, R-1): an outcome of the four,
// a summary, markdown within its limit, file and commit items whose path and sha are not blank,
// one-line texts (blocked_on, the reason: status_note holds 500 characters) within LineMax, and
// blocked_on only with an outcome that blocks the task.
func CheckResult(outcome *string, r Result, blockedOn, reason *string) error {
	var p problems
	switch {
	case outcome == nil:
		p.add(fieldOutcome, bad(FieldRequired, "is required: done, partial, blocked or failed"))
	case !validOutcome(*outcome):
		p.add(fieldOutcome, bad(FieldNotAllowed, "must be done, partial, blocked or failed"))
	case *outcome == string(OutcomeDone) && blockedOn != nil:
		p.add(fieldBlockedOn, bad(FieldNotAllowed, "is for partial, blocked or failed: a done task waits for nothing"))
	}
	if r.Summary == nil {
		p.add(fieldSummary, bad(FieldRequired, "is required: what is now true (R-1)"))
	} else {
		p.add(fieldSummary, markdownProblem(*r.Summary, false))
	}
	for _, f := range []struct {
		name string
		v    *string
	}{{fieldVerified, r.Verified}, {fieldNext, r.Next}, {fieldResultRaw, r.ResultRaw}} {
		if f.v != nil {
			p.add(f.name, markdownProblem(*f.v, true))
		}
	}
	for _, f := range r.Findings {
		p.add(fieldFindings, markdownProblem(f, false))
	}
	for _, f := range r.Changed {
		for _, s := range []*string{&f.Path, f.Repo, f.Note} {
			p.add(fieldChanged, lineProblem(s, LineMax))
		}
	}
	for _, c := range r.Commits {
		for _, s := range []*string{&c.SHA, c.Repo, c.URL, c.Title} {
			p.add(fieldCommits, lineProblem(s, LineMax))
		}
	}
	p.add(fieldBlockedOn, lineProblem(blockedOn, LineMax))
	p.add(fieldReason, lineProblem(reason, LineMax))
	return p.refusal("result")
}

func validOutcome(s string) bool {
	for _, o := range FinishOutcomes() {
		if s == string(o) {
			return true
		}
	}
	return false
}

// markdownProblem checks a markdown field: valid UTF-8, at most MarkdownMax bytes, and not blank
// unless blank may stand (verified, next and result_raw as the worker wrote them).
func markdownProblem(s string, blankOK bool) issue {
	switch {
	case !utf8.ValidString(s):
		return bad(FieldMalformed, notUTF8)
	case !blankOK && strings.TrimSpace(s) == "":
		return bad(FieldMalformed, "is empty")
	case len(s) > MarkdownMax:
		return tooLong(MarkdownMax, "is longer than %d bytes")
	}
	return issue{}
}

// ResultChanges is what the finish event records of the attempt (E-1): the outcome and each
// result field handed in, before null (R-3: they are written once).
func ResultChanges(a *Attempt) []Change {
	var changed, commits, findings any
	if a.Changed != nil {
		changed = a.Changed
	}
	if a.Commits != nil {
		commits = a.Commits
	}
	if a.Findings != nil {
		findings = a.Findings
	}
	return rowChanges(nil, row{
		names: []string{fieldOutcome, fieldSummary, fieldChanged, fieldCommits, fieldVerified, fieldFindings, fieldNext, fieldResultRaw},
		values: map[string]any{
			fieldOutcome: optional(a.Outcome), fieldSummary: optional(a.Summary), fieldChanged: changed, fieldCommits: commits,
			fieldVerified: optional(a.Verified), fieldFindings: findings, fieldNext: optional(a.Next), fieldResultRaw: optional(a.ResultRaw),
		},
	})
}
