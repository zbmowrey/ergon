package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
)

// SettingKind is the JSON type of a setting's value.
type SettingKind string

// The kinds.
const (
	SettingInteger SettingKind = "integer"
	SettingNumber  SettingKind = "number"
	SettingText    SettingKind = "string"
)

// SettingDef is one setting of 02#18 and 07#11: its key, its kind, its default and its rule.
// Values are JSON: an integer, a number or a string.
type SettingDef struct {
	Key     string      `json:"key"`
	Kind    SettingKind `json:"kind"`
	Default any         `json:"default"`
	// Min and Max bound a number (Max 0: no upper bound); Values lists a string's allowed values
	// (none: the setting's own rule).
	Min    float64  `json:"min"`
	Max    float64  `json:"max,omitempty"`
	Values []string `json:"values,omitempty"`
	Doc    string   `json:"doc"`
}

// The most a setting that becomes a duration may be, so none overflows one: a lease, a day; any
// other time, a year; a factor of a time, 100 (decision ERG-2287). A heartbeat interval is at most
// an hour, because the sweep waits one out after each start, and a task has at most 100 expired
// attempts (decision ERG-2321).
const (
	LeaseSecondsMax    = 86400
	heartbeatMax       = 3600
	expiredAttemptsMax = 100
	daysMax            = 365
	secondsMax         = daysMax * 86400
	factorMax          = 100
)

// agingDefaults are the statuses with a clock in 07#7.3, each with its slow and stuck defaults in
// seconds.
func agingDefaults() []struct {
	status      Status
	slow, stuck int64
} {
	const hour, day = 3600, 86400
	return []struct {
		status      Status
		slow, stuck int64
	}{
		{StatusInbox, 2 * day, 7 * day},
		{StatusReady, day, 3 * day},
		{StatusInProgress, 2 * hour, 8 * hour},
		{StatusBlocked, day, 3 * day},
		{StatusInReview, day, 3 * day},
	}
}

// Settings returns every setting, in 02#18's order (07#11 fixes the flow and dashboard ones).
func Settings() []SettingDef {
	n := func(key string, def int64, minimum float64, doc string) SettingDef {
		return SettingDef{Key: key, Kind: SettingInteger, Default: def, Min: minimum, Doc: doc}
	}
	upTo := func(s SettingDef, maximum float64) SettingDef { s.Max = maximum; return s }
	out := []SettingDef{
		{Key: SettingKeyPrefix, Kind: SettingText, Default: DefaultKeyPrefix, Doc: "Task keys (02#4.1): 1 to 10 capital letters"},
		upTo(n("lease.seconds", 1800, 1, "CL-4; a lane may override it"), LeaseSecondsMax),
		upTo(n("lease.heartbeat_seconds", 300, 1, "CL-4"), heartbeatMax),
		upTo(n("lease.late_after_seconds", 600, 1, "lease_state late, flag heartbeat_late"), secondsMax),
		upTo(n("lease.sweep_seconds", 30, 1, "CL-8"), secondsMax),
		upTo(n("lease.max_expired_attempts", 3, 1, "CL-8"), expiredAttemptsMax),
		n("attachments.max_total_bytes", 5368709120, 0, "AT-1, AR-09"),
		upTo(n("flow.start_after_seconds", 300, 0, "flag not_started"), secondsMax),
		{Key: "flow.over_expected_factor", Kind: SettingNumber, Default: 1.5, Min: 1, Max: factorMax, Doc: "flag over_expected"},
		n("flow.retried_after_attempts", 2, 1, "flag retried"),
	}
	for _, a := range agingDefaults() {
		out = append(out,
			upTo(n("flow.aging."+string(a.status)+".slow_seconds", a.slow, 0, "flag aging, 07#7.3; 0 means off"), secondsMax),
			upTo(n("flow.aging."+string(a.status)+".stuck_seconds", a.stuck, 0, "flag aging, 07#7.3; 0 means off"), secondsMax))
	}
	return append(out,
		SettingDef{Key: "flow.aging.mode", Kind: SettingText, Default: "adaptive", Values: []string{"adaptive", "fixed"}, Doc: "07#7.4"},
		SettingDef{Key: "flow.aging.adaptive_factor", Kind: SettingNumber, Default: 2.0, Min: 1, Max: factorMax, Doc: "07#7.4"},
		n("flow.aging.min_samples", 20, 1, "07#7.4"),
		upTo(n("flow.aging.window_days", 30, 1, "07#7.4"), daysMax),
		n("flow.min_samples", 5, 1, "07#10"),
		SettingDef{Key: "instance.time_zone", Kind: SettingText, Default: "UTC", Doc: "07#10: an IANA time zone"},
		n("dashboard.closed_window_days", 7, 1, "07#3.2"),
		n("dashboard.idle_window_hours", 24, 1, "07#3.4"),
		n("dashboard.refresh_seconds", 30, 1, "07#6"),
	)
}

// SettingNamed returns the setting with the key.
func SettingNamed(key string) (SettingDef, bool) {
	all := Settings()
	i := slices.IndexFunc(all, func(s SettingDef) bool { return s.Key == key })
	if i < 0 {
		return SettingDef{}, false
	}
	return all[i], true
}

// CheckSetting is setting.set's validation: the key must be a setting, and the value of its kind
// and within its rule. It returns the value as it is stored.
func CheckSetting(key string, value json.RawMessage) (json.RawMessage, error) {
	def, ok := SettingNamed(key)
	if !ok {
		return nil, &RefusalError{Code: CodeNotFound, Entity: EntitySetting, Detail: fmt.Sprintf("no setting %q; meta.describe lists them", key)}
	}
	var i issue
	switch {
	case len(bytes.TrimSpace(value)) == 0:
		i = bad(FieldRequired, "is required")
	case def.Kind == SettingText:
		i = def.checkText(value)
	default:
		i = def.checkNumber(value)
	}
	if i.text != "" {
		return nil, &RefusalError{Code: CodeValidationFailed, Detail: "the setting's value is not valid", Fields: []FieldProblem{i.of("value")}}
	}
	// Every value is a JSON scalar that decoded above, so trimmed it is its compact form.
	return json.RawMessage(bytes.TrimSpace(value)), nil
}

func (s SettingDef) checkNumber(value json.RawMessage) issue {
	var f float64
	if json.Unmarshal(value, &f) != nil {
		return bad(FieldWrongType, "must be a "+string(s.Kind))
	}
	if s.Capped(f) != f { // before the whole-number check, which a number past int64 fails
		most := fmt.Sprintf("must be at most %.0f", s.Max)
		if s.Max >= LeaseSecondsMax { // only seconds go this high; the Settings page takes minutes
			most += fmt.Sprintf(" seconds (%.0f hours)", s.Max/3600)
		}
		return bad(FieldOutOfRange, most)
	}
	if s.Kind == SettingInteger {
		var n int64
		if json.Unmarshal(value, &n) != nil {
			return bad(FieldWrongType, "must be a whole number")
		}
	}
	if _, storable := numberWrittenOut(string(bytes.TrimSpace(value))); !storable {
		return bad(FieldOutOfRange, fmt.Sprintf("has more digits than can be stored: at most %d after the decimal point", numberFractionMax))
	}
	if f < s.Min {
		return bad(FieldOutOfRange, fmt.Sprintf("must be at least %g", s.Min))
	}
	return issue{}
}

// Capped is v, or the setting's upper bound when v is over it: a value stored before the bound was
// set is still shown as it is, and counts as the bound.
func (s SettingDef) Capped(v float64) float64 {
	if s.Max == 0 {
		return v
	}
	return min(v, s.Max)
}

func (s SettingDef) checkText(value json.RawMessage) issue {
	var v string
	if json.Unmarshal(value, &v) != nil {
		return bad(FieldWrongType, "must be a string")
	}
	switch {
	case len(s.Values) > 0 && !slices.Contains(s.Values, v):
		return bad(FieldNotAllowed, fmt.Sprintf("must be one of %v", s.Values))
	case s.Key == SettingKeyPrefix && !prefixValid(v):
		return bad(FieldMalformed, "must be 1 to 10 capital letters A to Z")
	case s.Key == "instance.time_zone":
		if _, err := time.LoadLocation(v); err != nil || v == "" || v == "Local" {
			return bad(FieldNotAllowed, "must be an IANA time zone, such as Europe/Paris")
		}
	}
	return issue{}
}

// SettingID is the id a setting's events name as their entity_id: a settings row has its key and
// no id, so the id is the key's name-based UUID (version 5, under the URL namespace, of
// urn:ergon:setting:<key>), the same on every instance.
func SettingID(key string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("urn:ergon:setting:"+key))
}

// SettingChanges is what setting.set's event records: the value before (null when the setting
// had never been set) and after.
func SettingChanges(before, after json.RawMessage) []Change {
	if before == nil {
		before = json.RawMessage("null")
	}
	return []Change{{Field: "value", Before: before, After: after}}
}

// prefixValid is the key prefix's rule: 1 to 10 capital letters, so a key reads PREFIX-n.
func prefixValid(p string) bool {
	if p == "" || len(p) > 10 {
		return false
	}
	for _, r := range p {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
