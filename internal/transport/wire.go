package transport

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The wire forms REST and MCP share (04#2, 05#6): a task is its fields of 02#4 by name, an event
// the fields of 02#12, an id its string and a time RFC 3339 in UTC with microseconds. REST sends
// nulls (API-01); MCP leaves them out (MCP-08) through Compact.

// TimeFormat is every time on the wire (04#2).
const TimeFormat = "2006-01-02T15:04:05.000000Z07:00"

// TaskJSON is t as every field of the task's table by name, nil for null.
func TaskJSON(t domain.Task) map[string]any {
	out := make(map[string]any, len(domain.TaskFields()))
	for _, f := range domain.TaskFields() {
		out[f.Name] = wire(f.Get(&t))
	}
	return out
}

// TaskURL is the link to the task's detail pane (07#8: /t/<key> opens the List with it), under
// the instance's APP_URL.
func TaskURL(appURL, key string) string {
	return strings.TrimRight(appURL, "/") + "/t/" + key
}

// EventJSON is e as the fields of 02#12, nil for null; changes is [] when it lists none.
func EventJSON(e domain.Event) map[string]any {
	changes := e.Changes
	if changes == nil {
		changes = []domain.Change{}
	}
	return map[string]any{
		"seq": e.Seq, "id": e.ID.String(), "occurred_at": wire(e.OccurredAt), fieldActor: e.Actor.String(),
		fieldOnBehalfOf: orNil(e.OnBehalfOf), "session_ref": orNil(e.SessionRef), "worker_label": orNil(e.WorkerLabel),
		"surface": string(e.Surface), "action": e.Action, "entity": string(e.Entity), "entity_id": e.EntityID.String(),
		"task_id": orNil(e.TaskID), "attempt_id": orNil(e.AttemptID), "changes": changes, "reason": orNil(e.Reason),
		"from_status": orNil(e.FromStatus), "to_status": orNil(e.ToStatus), "task_version": orNil(e.TaskVersion),
		"request_id": orNil(e.RequestID), "idempotency_key": orNil(e.IdempotencyKey),
	}
}

// Compact is m without its null members (MCP-08). An empty list stays: none is not unknown.
func Compact(m map[string]any) map[string]any {
	out := maps.Clone(m)
	maps.DeleteFunc(out, func(_ string, v any) bool { return v == nil })
	return out
}

// wire is a value a field's Get returns in its JSON form.
func wire(v any) any {
	switch x := v.(type) {
	case time.Time:
		return x.UTC().Format(TimeFormat)
	case uuid.UUID:
		return x.String()
	case domain.Status:
		return string(x)
	}
	return v
}

func orNil[T any](p *T) any {
	if p == nil {
		return nil
	}
	return wire(*p)
}

// DecodeTaskInput reads a task's fields from JSON by name into the Go types of the field table:
// null clears a field (OP-6); a value of the wrong JSON type is named in one validation_failed.
// A name that is not a field is passed on, so the core's check names it (CheckInput).
func DecodeTaskInput(raw map[string]json.RawMessage) (domain.Input, error) {
	in := domain.Input{}
	var problems []domain.FieldProblem
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		f, ok := domain.FieldNamed(name)
		if !ok {
			in[name] = nil
			continue
		}
		v, err := decodeValue(f, raw[name])
		if errors.Is(err, errNoZone) {
			problems = append(problems, domain.FieldProblem{Field: name, Code: domain.FieldMalformed, Problem: noZoneProblem})
			continue
		}
		if err != nil {
			problems = append(problems, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "must be of type " + string(f.Kind)})
			continue
		}
		in[name] = v
	}
	if len(problems) > 0 {
		return nil, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the task input is not valid", Fields: problems}
	}
	return in, nil
}

var errNotJSONObject = errors.New("transport: not a JSON object")

// errNoZone is a time written without its zone (P-21 criterion 3): Ergon will not guess one.
var errNoZone = errors.New("transport: a time with no zone")

// noZoneProblem is what the refusal of a time with no zone asks for.
const noZoneProblem = "has no time zone: add one, as in 2026-12-20T09:00:00-05:00 or 2026-12-20T14:00:00Z"

// parseTime reads an RFC 3339 time. A time that would parse but for its missing zone is errNoZone,
// so the refusal can ask for the zone rather than call the value the wrong type.
func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err == nil {
		return t, nil
	}
	// The forms of a time that lacks only its zone.
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04", "2006-01-02"} {
		if _, e := time.Parse(layout, s); e == nil {
			return time.Time{}, errNoZone
		}
	}
	return time.Time{}, err
}

func decodeValue(f domain.Field, raw json.RawMessage) (any, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil //nolint:nilnil // null is a value here: it clears the field (OP-6)
	}
	switch {
	case f.Kind == domain.KindInt:
		if most, past := PastInt64(raw); past {
			return most, nil // over any field's bound, so the core refuses it as it does the next one down
		}
		return decodeAs[int64](raw)
	case f.Kind == domain.KindBool:
		return decodeAs[bool](raw)
	case f.Kind == domain.KindTextSet:
		return decodeAs[[]string](raw)
	case f.Kind == domain.KindTime:
		s, err := decodeAs[string](raw)
		if err != nil {
			return nil, err
		}
		return parseTime(s)
	case f.Kind == domain.KindUUID, f.Kind == domain.KindRef && f.Of != "lane":
		s, err := decodeAs[string](raw)
		if err != nil {
			return nil, err
		}
		return uuid.Parse(s)
	case f.Kind == domain.KindJSON:
		if t := bytes.TrimSpace(raw); len(t) == 0 || t[0] != '{' {
			return nil, errNotJSONObject
		}
		return json.RawMessage(bytes.Clone(raw)), nil
	}
	return decodeAs[string](raw)
}

// PastInt64 says whether raw is a whole number that int64 cannot hold, and gives the nearest it can.
func PastInt64(raw json.RawMessage) (int64, bool) {
	n, err := strconv.ParseInt(string(bytes.TrimSpace(raw)), 10, 64)
	return n, errors.Is(err, strconv.ErrRange)
}

func decodeAs[T any](raw json.RawMessage) (T, error) {
	var v T
	err := json.Unmarshal(raw, &v)
	return v, err
}
