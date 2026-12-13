package ops_test

import (
	"context"
	"reflect"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's lane writes (TS-2, W2-13). The domain's SaveLane and ArchiveLane are the oracle
// (W2-41a).

var laneKeys = []string{"opus", "sonnet", "fable", domain.LaneAny, "Bad Key"}

func (m *model) laneSave(rt *rapid.T) {
	c := setupCaller(rt)
	in := ops.LaneSaveInput{Lane: domain.LaneSave{
		Key:         rapid.SampledFrom(laneKeys).Draw(rt, "key"),
		Name:        rapid.SampledFrom([]string{"A lane", "Another", " "}).Draw(rt, "name"),
		AcceptsFrom: rapid.SliceOfN(rapid.SampledFrom(laneKeys[:4]), 0, 2).Draw(rt, "accepts from"),
		Guarded:     rapid.Bool().Draw(rt, "guarded"),
		Position:    rapid.SampledFrom([]*int64{nil, new(int64(0)), new(int64(5))}).Draw(rt, "position"),
	}}
	known := m.lanesKnown(rt)
	before := m.written()
	got, err := m.h.SaveLane(context.Background(), c, in)
	code := m.admits(rt, c, domain.CapAdmin)
	if code == "" {
		code = codeOf(domain.CheckLaneSave(in.Lane))
	}
	var want domain.Lane
	var prev *domain.Lane
	if code == "" {
		others := map[string]domain.Lane{}
		for k, l := range known {
			if k == in.Lane.Key {
				prev = &l
			} else {
				others[k] = l
			}
		}
		var refusal error
		want, refusal = domain.SaveLane(prev, in.Lane, others, got.Lane.ID)
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "lane.save", err, code)
		m.nothingWritten(rt, before, "a refused lane.save")
	case err != nil || !reflect.DeepEqual(got.Lane, want) || got.Created != (prev == nil):
		rt.Fatalf("lane.save answered %+v (error %v); want %+v", got, err, want)
	case len(domain.LaneChanges(prev, want)) == 0:
		m.nothingWritten(rt, before, "a lane.save that changes nothing")
	default:
		m.oneEvent(rt, before, ops.OpLaneSave, domain.EntityLane)
		known[want.Key] = want
	}
}

func (m *model) laneArchive(rt *rapid.T) {
	c := setupCaller(rt)
	key := rapid.SampledFrom(laneKeys).Draw(rt, "key")
	known := m.lanesKnown(rt)
	before := m.written()
	got, err := m.h.ArchiveLane(context.Background(), c, ops.LaneArchiveInput{Key: key})
	code := m.admits(rt, c, domain.CapAdmin)
	prev, ok := known[key]
	if code == "" && !ok {
		code = domain.CodeNotFound
	}
	var want domain.Lane
	var changed bool
	if code == "" {
		var refusal error
		want, changed, refusal = domain.ArchiveLane(prev, m.h.Clock.Now())
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "lane.archive", err, code)
		m.nothingWritten(rt, before, "a refused lane.archive")
	case err != nil || !reflect.DeepEqual(got, want):
		rt.Fatalf("lane.archive %s answered %+v (error %v); want %+v", key, got, err, want)
	case !changed:
		m.nothingWritten(rt, before, "archiving an archived lane")
	default:
		m.oneEvent(rt, before, ops.OpLaneArchive, domain.EntityLane)
		known[key] = want
	}
}
