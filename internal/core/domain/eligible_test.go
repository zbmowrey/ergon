package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestNotEligibleBecauseNamesEachPartOfCL1(t *testing.T) {
	now := fixedNow()
	ready := readyTask("ready")
	cases := []struct {
		name  string
		task  domain.Task
		facts domain.EligibilityFacts
		want  []string
	}{
		{"eligible", ready, domain.EligibilityFacts{Dependencies: []domain.Status{"done"}}, nil},
		{"not ready", readyTask("inbox"), domain.EligibilityFacts{}, []string{"status"}},
		{"a group", with(ready, func(t *domain.Task) { t.Type = domain.TypeGroup }), domain.EligibilityFacts{}, []string{"parent"}},
		{"a parent", ready, domain.EligibilityFacts{HasChildren: true}, []string{"parent"}},
		{"waits on a dependency", ready, domain.EligibilityFacts{Dependencies: []domain.Status{"done", "in_progress"}}, []string{"dependency_open"}},
		{"a dependency dropped", ready, domain.EligibilityFacts{Dependencies: []domain.Status{"dropped"}}, []string{"dependency_dropped"}},
		{"not before", with(ready, func(t *domain.Task) { t.NotBefore = new(now.Add(time.Minute)) }), domain.EligibilityFacts{}, []string{"not_before"}},
		{"not before has come", with(ready, func(t *domain.Task) { t.NotBefore = new(now) }), domain.EligibilityFacts{}, nil},
		{"lane archived", ready, domain.EligibilityFacts{LaneArchived: true}, []string{"lane_archived"}},
		{"no approval", with(ready, func(t *domain.Task) { t.RequiresApproval = true }), domain.EligibilityFacts{Approval: true}, []string{"approval"}},
		{"no approval, passkeys off", with(ready, func(t *domain.Task) { t.RequiresApproval = true }), domain.EligibilityFacts{}, nil},
	}
	for _, c := range cases {
		if got := domain.NotEligibleBecause(&c.task, c.facts, now); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	r, _ := domain.RefusalOf(domain.NotEligibleError([]string{"status"}))
	if r.Code != domain.CodeNotEligible || !slices.Equal(r.NotEligibleBecause, []string{"status"}) {
		t.Errorf("NotEligibleError: %+v", r)
	}
}

func TestALaneTakesItsOwnAnyAndWhenAskedWhatItAccepts(t *testing.T) {
	opus := domain.Lane{Key: "opus", AcceptsFrom: []string{"sonnet"}}
	cases := []struct {
		lane           *string
		include        bool
		fits, accepted bool
	}{
		{new("opus"), false, true, false},
		{new("any"), false, true, false},
		{new("sonnet"), false, false, false},
		{new("sonnet"), true, true, true},
		{new("fable"), true, false, false},
		{nil, true, false, false},
	}
	for _, c := range cases {
		if fits, accepted := domain.LaneFits(c.lane, opus, c.include); fits != c.fits || accepted != c.accepted {
			t.Errorf("lane %v include %v: %v %v", c.lane, c.include, fits, accepted)
		}
	}
	kinded := domain.Task{AgentKind: new("claude-code")}
	if !domain.AgentKindFits(&domain.Task{}, nil) || domain.AgentKindFits(&kinded, nil) ||
		domain.AgentKindFits(&kinded, new("codex")) || !domain.AgentKindFits(&kinded, new("claude-code")) {
		t.Error("AgentKindFits")
	}
}
