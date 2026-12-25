package domain_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestEverySettingsDefaultIsValidAndKeysAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range domain.Settings() {
		if seen[s.Key] {
			t.Errorf("%s twice", s.Key)
		}
		seen[s.Key] = true
		raw, err := json.Marshal(s.Default)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := domain.CheckSetting(s.Key, raw); err != nil {
			t.Errorf("%s: its default %s is refused: %v", s.Key, raw, err)
		}
	}
	// 02#18's table and 07#11's, by key (the aging keys per status of 07#7.3).
	for _, key := range []string{
		"instance.key_prefix", "lease.seconds", "lease.heartbeat_seconds", "lease.late_after_seconds", "lease.sweep_seconds",
		"lease.max_expired_attempts", "attachments.max_total_bytes", "flow.start_after_seconds", "flow.over_expected_factor",
		"flow.retried_after_attempts", "flow.aging.inbox.slow_seconds", "flow.aging.in_review.stuck_seconds", "flow.aging.mode",
		"flow.aging.adaptive_factor", "flow.aging.min_samples", "flow.aging.window_days", "flow.min_samples", "instance.time_zone",
		"dashboard.closed_window_days", "dashboard.idle_window_hours", "dashboard.refresh_seconds",
	} {
		if !seen[key] {
			t.Errorf("setting %s of 02#18 or 07#11 is missing", key)
		}
	}
}

func TestCheckSettingRefusesWhatTheRuleDoesNot(t *testing.T) {
	for _, c := range []struct {
		key, value string
		code       domain.Code
		field      domain.FieldCode
	}{
		{"no.such.setting", "1", domain.CodeNotFound, ""},
		{"lease.seconds", `"1800"`, domain.CodeValidationFailed, domain.FieldWrongType},
		{"lease.seconds", "1.5", domain.CodeValidationFailed, domain.FieldWrongType},
		{"lease.seconds", "0", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"lease.seconds", "86401", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"lease.seconds", "9223372036854775807", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"lease.seconds", "99999999999999999999", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"lease.sweep_seconds", "31536001", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"lease.heartbeat_seconds", "3601", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"lease.max_expired_attempts", "101", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"lease.max_expired_attempts", "9223372036854775807", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"flow.aging.adaptive_factor", "100.5", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"flow.aging.window_days", "366", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"flow.over_expected_factor", "0.5", domain.CodeValidationFailed, domain.FieldOutOfRange},
		{"flow.aging.mode", `"sometimes"`, domain.CodeValidationFailed, domain.FieldNotAllowed},
		{"flow.aging.mode", "3", domain.CodeValidationFailed, domain.FieldWrongType},
		{"instance.key_prefix", `"erg-1"`, domain.CodeValidationFailed, domain.FieldMalformed},
		{"instance.key_prefix", `"ABCDEFGHIJK"`, domain.CodeValidationFailed, domain.FieldMalformed},
		{"instance.time_zone", `"Mars/Olympus"`, domain.CodeValidationFailed, domain.FieldNotAllowed},
		{"instance.time_zone", `"Local"`, domain.CodeValidationFailed, domain.FieldNotAllowed},
	} {
		_, err := domain.CheckSetting(c.key, json.RawMessage(c.value))
		r, ok := domain.RefusalOf(err)
		if !ok || r.Code != c.code || c.field != "" && (len(r.Fields) != 1 || r.Fields[0].Code != c.field || r.Fields[0].Field != "value") {
			t.Errorf("%s = %s: %v, want %s %s", c.key, c.value, err, c.code, c.field)
		}
	}
	got, err := domain.CheckSetting("flow.over_expected_factor", json.RawMessage(" 2.25 "))
	if err != nil || string(got) != "2.25" {
		t.Errorf("a good value: %s, %v", got, err)
	}
	if got, err := domain.CheckSetting("instance.time_zone", json.RawMessage(`"Europe/Paris"`)); err != nil || string(got) != `"Europe/Paris"` {
		t.Errorf("a zone: %s, %v", got, err)
	}
}

// Every lease setting has an upper bound, and so has every other setting that becomes a duration or
// multiplies one; each takes its bound (ERG-2287, ERG-2321).
func TestEveryLeaseAndDurationSettingHasAnUpperBound(t *testing.T) {
	for _, s := range domain.Settings() {
		bounded := strings.HasPrefix(s.Key, "lease.") || strings.HasSuffix(s.Key, "_seconds") && !strings.HasPrefix(s.Key, "dashboard.") || s.Kind == domain.SettingNumber || s.Key == "flow.aging.window_days"
		if bounded != (s.Max != 0) {
			t.Errorf("%s: upper bound %.0f", s.Key, s.Max)
		}
		if s.Max == 0 {
			continue
		}
		if _, err := domain.CheckSetting(s.Key, json.RawMessage(strconv.FormatFloat(s.Max, 'f', -1, 64))); err != nil {
			t.Errorf("%s: its upper bound is refused: %v", s.Key, err)
		}
	}
	for key, most := range map[string]float64{"lease.seconds": 86400, "lease.heartbeat_seconds": 3600, "lease.max_expired_attempts": 100} {
		if s, _ := domain.SettingNamed(key); s.Max != most {
			t.Errorf("%s: at most %.0f, want %.0f", key, s.Max, most)
		}
	}
}

func TestLimitsAreNamedOnceAndPositive(t *testing.T) {
	var names []string
	for _, l := range domain.Limits() {
		if slices.Contains(names, l.Name) || l.Value <= 0 || l.Unit == "" || l.Rule == "" {
			t.Errorf("limit %+v", l)
		}
		names = append(names, l.Name)
	}
}
