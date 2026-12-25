package domain

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Lane is a queue a task is routed to (docs/02-domain-model.md section 6). Its key is its unique,
// unchanging name; the id is what its events point at. A nullable field is a pointer.
type Lane struct {
	ID           uuid.UUID
	Key          string
	Name         string
	Description  *string
	AcceptsFrom  []string // lane keys, sorted, never nil
	Guarded      bool
	LeaseSeconds *int64
	Position     int64
	ArchivedAt   *time.Time
}

// LaneAny is the built-in lane, for work any consumer may take (02#6, LN-1).
const (
	LaneAny = "any"
	anyID   = "00000000-0000-4000-8000-000000000101"
)

// BuiltinLane is the lane the first migration writes (decision W2-13a).
func BuiltinLane() Lane {
	return Lane{ID: uuid.MustParse(anyID), Key: LaneAny, Name: "Any", AcceptsFrom: []string{}}
}

// LaneSave is what lane.save takes: the lane's writable fields (02#6, Writes O). It is an upsert
// keyed by key, which never changes; a field left out takes its default, and position left out
// keeps the lane where it is, or puts a new one last (decision W2-13b).
type LaneSave struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Description  *string  `json:"description,omitempty"`
	AcceptsFrom  []string `json:"accepts_from,omitempty"`
	Guarded      bool     `json:"guarded"`
	LeaseSeconds *int64   `json:"lease_seconds,omitempty"`
	Position     *int64   `json:"position,omitempty"`
}

// CheckLaneSave is the pure validation of lane.save's input: the key's slug rule, a name and a
// description of one line, accepted lanes that are slugs other than the lane itself, a lease
// from 1 to LeaseSecondsMax and a position of at least 0.
func CheckLaneSave(in LaneSave) error {
	var p problems
	if !SlugValid(in.Key) {
		p.add(fieldKey, bad(FieldMalformed, slugRule))
	}
	p.add(fieldName, lineProblem(&in.Name, TitleMax))
	p.add(fieldDescription, lineProblem(in.Description, LineMax))
	for _, k := range in.AcceptsFrom {
		switch {
		case !SlugValid(k):
			p.add("accepts_from", bad(FieldMalformed, "holds "+k+", which is not a lane key"))
		case k == in.Key:
			p.add("accepts_from", bad(FieldNotAllowed, "a lane does not accept from itself"))
		default:
			continue
		}
		break
	}
	if in.LeaseSeconds != nil && (*in.LeaseSeconds < 1 || *in.LeaseSeconds > LeaseSecondsMax) {
		p.add("lease_seconds", bad(FieldOutOfRange, fmt.Sprintf("must be from 1 to %d, or null for the instance setting", LeaseSecondsMax)))
	}
	if in.Position != nil && *in.Position < 0 {
		p.add(fieldPosition, bad(FieldOutOfRange, "must be at least 0"))
	}
	return p.refusal("lane")
}

// SaveLane applies a checked lane.save to the stored lane before (nil for a new one, which takes
// id), given every other lane of the instance by key. It holds rule LN-3 both ways: no accepted
// lane is guarded, and a lane another accepts from cannot become guarded. Every accepted lane
// must exist, and the built-in lane any is never guarded.
func SaveLane(before *Lane, in LaneSave, others map[string]Lane, id uuid.UUID) (Lane, error) {
	accepts := sortedSet(in.AcceptsFrom)
	for _, k := range accepts {
		other, ok := others[k]
		switch {
		case !ok:
			return Lane{}, invalid("accepts_from", "names "+k+", which is not a lane")
		case other.Guarded:
			return Lane{}, invalid("accepts_from", k+" is guarded, and a guarded lane is never in accepts_from (LN-3)")
		}
	}
	if in.Guarded {
		if in.Key == LaneAny {
			return Lane{}, invalid("guarded", "the built-in lane any cannot be guarded")
		}
		for _, k := range sortedKeys(others) {
			if slices.Contains(others[k].AcceptsFrom, in.Key) {
				return Lane{}, invalid("guarded", k+" accepts from this lane, so it cannot be guarded (LN-3)")
			}
		}
	}
	after := Lane{
		ID: id, Key: in.Key, Name: in.Name, Description: in.Description, AcceptsFrom: accepts,
		Guarded: in.Guarded, LeaseSeconds: in.LeaseSeconds, Position: nextPosition(others),
	}
	if before != nil {
		after.ID, after.Position, after.ArchivedAt = before.ID, before.Position, before.ArchivedAt
	}
	if in.Position != nil {
		after.Position = *in.Position
	}
	return after, nil
}

// ArchiveLane sets archived_at on l, and reports whether it changed: a lane archived already stays
// as it was (E-2). The built-in lane any cannot be archived.
func ArchiveLane(l Lane, now time.Time) (Lane, bool, error) {
	switch {
	case l.Key == LaneAny:
		return Lane{}, false, invalid("lane", "the built-in lane any cannot be archived")
	case l.ArchivedAt != nil:
		return l, false, nil
	}
	l.ArchivedAt = &now
	return l, true, nil
}

// LaneChanges is what an event about a lane records (E-1): the fields that differ.
func LaneChanges(before *Lane, after Lane) []Change {
	if before == nil {
		return rowChanges(nil, laneRow(after))
	}
	b := laneRow(*before)
	return rowChanges(&b, laneRow(after))
}

func laneRow(l Lane) row {
	return row{
		names: []string{fieldKey, fieldName, fieldDescription, "accepts_from", "guarded", "lease_seconds", fieldPosition, "archived_at"},
		values: map[string]any{
			fieldKey: l.Key, fieldName: l.Name, fieldDescription: optional(l.Description), "accepts_from": sortedSet(l.AcceptsFrom),
			"guarded": l.Guarded, "lease_seconds": optional(l.LeaseSeconds), fieldPosition: l.Position,
			"archived_at": optional(l.ArchivedAt),
		},
	}
}

// nextPosition is one after the last lane's position: where a new lane goes.
func nextPosition(lanes map[string]Lane) int64 {
	var last int64 = -1
	for _, l := range lanes {
		last = max(last, l.Position)
	}
	return positionAfter(last)
}

// positionAfter is the place after position, or position itself when it is the greatest there is:
// lanes and views that share a place are in order of their keys or names.
func positionAfter(position int64) int64 {
	return min(position, math.MaxInt64-1) + 1
}

func sortedKeys(lanes map[string]Lane) []string {
	keys := make([]string, 0, len(lanes))
	for k := range lanes {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
