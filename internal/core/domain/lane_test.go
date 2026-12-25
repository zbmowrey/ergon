package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func lanes(ls ...domain.Lane) map[string]domain.Lane {
	out := map[string]domain.Lane{}
	for _, l := range ls {
		out[l.Key] = l
	}
	return out
}

func TestBuiltinLane(t *testing.T) {
	if l := domain.BuiltinLane(); l.Key != domain.LaneAny || l.Guarded || l.AcceptsFrom == nil {
		t.Errorf("any: %+v", l)
	}
}

func TestCheckLaneSaveRefusesEachBadField(t *testing.T) {
	cases := map[string]struct {
		in    domain.LaneSave
		field string
	}{
		"key":         {domain.LaneSave{Key: "Opus", Name: "Opus"}, "key"},
		"name":        {domain.LaneSave{Key: "opus", Name: ""}, "name"},
		"description": {domain.LaneSave{Key: "opus", Name: "Opus", Description: new("a\nb")}, "description"},
		"accepts bad": {domain.LaneSave{Key: "opus", Name: "Opus", AcceptsFrom: []string{"Son net"}}, "accepts_from"},
		"accepts own": {domain.LaneSave{Key: "opus", Name: "Opus", AcceptsFrom: []string{"sonnet", "opus"}}, "accepts_from"},
		"lease":       {domain.LaneSave{Key: "opus", Name: "Opus", LeaseSeconds: new(int64(0))}, "lease_seconds"},
		"lease over":  {domain.LaneSave{Key: "opus", Name: "Opus", LeaseSeconds: new(int64(86401))}, "lease_seconds"},
		"lease huge":  {domain.LaneSave{Key: "opus", Name: "Opus", LeaseSeconds: new(int64(math.MaxInt64))}, "lease_seconds"},
		"position":    {domain.LaneSave{Key: "opus", Name: "Opus", Position: new(int64(-1))}, "position"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) { refusedOn(t, domain.CheckLaneSave(c.in), domain.CodeValidationFailed, c.field) })
	}
	good := domain.LaneSave{Key: "opus", Name: "Opus", Description: new("Hard work"), AcceptsFrom: []string{"sonnet"}, LeaseSeconds: new(int64(86400)), Position: new(int64(0))}
	if err := domain.CheckLaneSave(good); err != nil {
		t.Errorf("a good lane: %v", err)
	}
}

func TestSaveLaneHoldsLN3BothWays(t *testing.T) {
	fable := domain.Lane{Key: "fable", Name: "Fable", Guarded: true, Position: 1}
	sonnet := domain.Lane{Key: "sonnet", Name: "Sonnet", Position: 2}
	opus := domain.Lane{Key: "opus", Name: "Opus", AcceptsFrom: []string{"sonnet"}, Position: 3}
	others := lanes(domain.BuiltinLane(), fable, sonnet, opus)

	_, err := domain.SaveLane(nil, domain.LaneSave{Key: "haiku", Name: "Haiku", AcceptsFrom: []string{"fable"}}, others, uuid.New())
	refusedOn(t, err, domain.CodeValidationFailed, "accepts_from")
	_, err = domain.SaveLane(nil, domain.LaneSave{Key: "haiku", Name: "Haiku", AcceptsFrom: []string{"nowhere"}}, others, uuid.New())
	refusedOn(t, err, domain.CodeValidationFailed, "accepts_from")
	_, err = domain.SaveLane(&sonnet, domain.LaneSave{Key: "sonnet", Name: "Sonnet", Guarded: true}, lanes(domain.BuiltinLane(), fable, opus), uuid.New())
	refusedOn(t, err, domain.CodeValidationFailed, "guarded")
	anyLane := domain.BuiltinLane()
	_, err = domain.SaveLane(&anyLane, domain.LaneSave{Key: "any", Name: "Any", Guarded: true}, lanes(fable), uuid.New())
	refusedOn(t, err, domain.CodeValidationFailed, "guarded")

	// A guarded lane's own accepts_from may hold anything that is not guarded.
	id := uuid.New()
	g, err := domain.SaveLane(nil, domain.LaneSave{Key: "gpt", Name: "GPT", Guarded: true, AcceptsFrom: []string{"opus", "sonnet", "opus"}}, others, id)
	if err != nil || g.ID != id || g.Position != 4 || len(g.AcceptsFrom) != 2 || !g.Guarded {
		t.Fatalf("a new guarded lane: %+v %v", g, err)
	}
	if got := domain.LaneChanges(nil, g); len(got) != 5 {
		t.Errorf("a new lane's changes: %+v", got)
	}
}

func TestSaveLaneKeepsIDPositionAndArchive(t *testing.T) {
	archived := setUpAt
	before := domain.Lane{ID: uuid.New(), Key: "opus", Name: "Opus", AcceptsFrom: []string{}, Position: 7, ArchivedAt: &archived}
	after, err := domain.SaveLane(&before, domain.LaneSave{Key: "opus", Name: "Opus 5"}, lanes(domain.BuiltinLane()), uuid.New())
	if err != nil || after.ID != before.ID || after.Position != 7 || after.ArchivedAt == nil {
		t.Fatalf("an update: %+v %v", after, err)
	}
	moved, err := domain.SaveLane(&before, domain.LaneSave{Key: "opus", Name: "Opus", Position: new(int64(0))}, nil, uuid.New())
	if err != nil || moved.Position != 0 {
		t.Fatalf("a move: %+v %v", moved, err)
	}
	if got := domain.LaneChanges(&before, after); len(got) != 1 || got[0].Field != "name" {
		t.Errorf("changes: %+v", got)
	}
}

func TestArchiveLane(t *testing.T) {
	_, _, err := domain.ArchiveLane(domain.BuiltinLane(), setUpAt)
	refusedOn(t, err, domain.CodeValidationFailed, "lane")
	l := domain.Lane{Key: "opus", Name: "Opus"}
	a, changed, err := domain.ArchiveLane(l, setUpAt)
	if err != nil || !changed || !a.ArchivedAt.Equal(setUpAt) {
		t.Fatalf("archive: %+v %v %v", a, changed, err)
	}
	again, changed, err := domain.ArchiveLane(a, setUpAt.Add(time.Hour))
	if err != nil || changed || !again.ArchivedAt.Equal(setUpAt) {
		t.Errorf("archive twice: %+v %v %v", again, changed, err)
	}
}
