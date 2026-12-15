// Package settings is the Settings page at /settings (07#3.6, roadmap row W6-06): every threshold
// of 07#11 with its value, each changed by setting.set with a reason. In phase 6 the page holds
// thresholds only (P6-c); beside each is the median and 85th percentile stay of its status over the last 30 days (W6-08).
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// The units a threshold is shown and edited in.
const (
	UnitMinutes  = "minutes"
	UnitFactor   = "factor"
	UnitAttempts = "attempts"
)

// The levels a threshold marks (07#7.1).
const (
	levelSlow  = "slow"
	levelStuck = "stuck"
)

// threshold is one threshold the page edits: its setting, its words and how it is entered.
type threshold struct {
	key, label, flag, level, unit string
	off                           bool // 0 turns the flag off (ageing only, RF-07)
}

// thresholds are 07#11's thresholds in 07#7.1's order, then 07#7.3's per status.
func thresholds() []threshold {
	out := []threshold{
		{"lease.late_after_seconds", "No heartbeat for", "heartbeat_late", levelStuck, UnitMinutes, false},
		{"flow.start_after_seconds", "Claimed but not started for", "not_started", levelSlow, UnitMinutes, false},
		{"flow.over_expected_factor", "Over its own estimate by", "over_expected", levelSlow, UnitFactor, false},
		{"flow.retried_after_attempts", "Attempts before retried", "retried", levelSlow, UnitAttempts, false},
	}
	for _, s := range []struct {
		status domain.Status
		words  string
	}{
		{domain.StatusInbox, "Inbox"},
		{domain.StatusReady, "Ready"},
		{domain.StatusInProgress, "In progress"},
		{domain.StatusBlocked, "Blocked (quiet time)"},
		{domain.StatusInReview, "In review"},
	} {
		base := "flow.aging." + string(s.status)
		out = append(out,
			threshold{base + ".slow_seconds", s.words + ": slow after", "aging", levelSlow, UnitMinutes, true},
			threshold{base + ".stuck_seconds", s.words + ": stuck after", "aging", levelStuck, UnitMinutes, true})
	}
	return out
}

func thresholdNamed(key string) (threshold, bool) {
	for _, t := range thresholds() {
		if t.key == key {
			return t, true
		}
	}
	return threshold{}, false
}

// Row is a threshold as the page shows it: the value and default in the row's unit (minutes for
// times), and whether 0 (off) is allowed.
type Row struct {
	Key       string     `json:"key"`
	Label     string     `json:"label"`
	Flag      string     `json:"flag"`
	Level     string     `json:"level"`
	Unit      string     `json:"unit"`
	Value     float64    `json:"value"`
	Default   float64    `json:"default"`
	OffAllows bool       `json:"off_allowed"`
	UpdatedAt *time.Time `json:"updated_at"`
	// Measured is the status's completed stays of the last 30 days (07#3.6, W6-08); null for a
	// threshold no stay measures (heartbeat, estimate, attempts).
	Measured *Measured `json:"measured"`
}

// Measured is a status's median and 85th percentile stay, in seconds, over N stays; TooFew
// (under flow.min_samples) gives no values (O-20 criterion 4).
type Measured struct {
	Status string  `json:"status"`
	N      int     `json:"n"`
	TooFew bool    `json:"too_few"`
	Median float64 `json:"median_seconds"`
	P85    float64 `json:"p85_seconds"`
}

// measureDays is the window the measured times cover (07#3.6).
const measureDays = 30

// measuredStatus is the status whose stays measure a threshold: its own for an ageing threshold,
// claimed for "claimed but not started"; "" when none does.
func measuredStatus(key string) domain.Status {
	if key == "flow.start_after_seconds" {
		return domain.StatusClaimed
	}
	if rest, ok := strings.CutPrefix(key, "flow.aging."); ok {
		status, _, _ := strings.Cut(rest, ".")
		return domain.Status(status)
	}
	return ""
}

// measure is the stays of the last 30 days by status, from flow.summary.
func measure(ctx context.Context, core *ops.Core, caller domain.Caller) (map[domain.Status]Measured, error) {
	s, err := core.SummarizeFlow(ctx, caller, ops.FlowQuery{Attention: 1, Days: measureDays})
	if err != nil || s.Period == nil {
		return nil, err
	}
	out := map[domain.Status]Measured{}
	for status, st := range s.Period.TimeInStatus {
		out[status] = Measured{
			Status: string(status), N: st.N, TooFew: st.TooFew, Median: st.Median.Seconds(), P85: st.P85.Seconds(),
		}
	}
	return out, nil
}

// Section is the page's list: its rows, or the sentence shown instead when the read was refused.
type Section struct {
	Items   []Row  `json:"items"`
	Problem string `json:"problem"`
}

// Index renders the page inside the frame; the list reloads on every signal, so a change made
// elsewhere shows within one refresh (O-13 criterion 1).
func Index(r *web.Request) *web.Response {
	core, caller := services.From(r).Core, frame.Caller(r)
	props := inertia.Props{
		"thresholds": inertia.Lazy(func(ctx context.Context) (Section, error) {
			return read(ctx, core, caller)
		}).LiveOn(realtime.Instance, realtime.Signal{}),
	}
	return inertia.Render("Settings", frame.With(r, props))
}

func read(ctx context.Context, core *ops.Core, caller domain.Caller) (Section, error) {
	meta, err := core.DescribeMeta(ctx, caller)
	if err != nil {
		problem, ok := services.Problem(err)
		if !ok {
			return Section{}, err
		}
		return Section{Items: []Row{}, Problem: problem}, nil
	}
	values := map[string]ops.SettingValue{}
	for _, s := range meta.Settings {
		values[s.Key] = s
	}
	stays, err := measure(ctx, core, caller)
	if err != nil {
		problem, ok := services.Problem(err)
		if !ok {
			return Section{}, err
		}
		return Section{Items: []Row{}, Problem: problem}, nil
	}
	out := Section{Items: []Row{}}
	for _, t := range thresholds() {
		s := values[t.key]
		var value float64
		if err := json.Unmarshal(s.Value, &value); err != nil {
			return Section{}, fmt.Errorf("setting %s: %w", t.key, err)
		}
		def := toFloat(s.Default)
		if t.unit == UnitMinutes {
			value, def = value/60, def/60
		}
		out.Items = append(out.Items, Row{
			Key: t.key, Label: t.label, Flag: t.flag, Level: t.level, Unit: t.unit,
			Value: value, Default: def, OffAllows: t.off, UpdatedAt: s.UpdatedAt,
			Measured: measuredFor(stays, t.key),
		})
	}
	return out, nil
}

// measuredFor is the measure of the threshold's status; a status with no stay in the window has
// none to show, which reads as too few (n = 0).
func measuredFor(stays map[domain.Status]Measured, key string) *Measured {
	status := measuredStatus(key)
	if status == "" {
		return nil
	}
	m, ok := stays[status]
	if !ok {
		m = Measured{Status: string(status), TooFew: true}
	}
	return &m
}

// toFloat reads a default: the domain's defaults are int64 or float64.
func toFloat(v any) float64 {
	if n, ok := v.(int64); ok {
		return float64(n)
	}
	f, _ := v.(float64)
	return f
}

// Change is the form under one threshold: the setting, the new value in the row's unit, and why.
type Change struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
}

// Rules requires the setting; the value and the reason are checked below and by the core, so
// each refusal reads as a sentence on the page.
func (f *Change) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Required))
}

// Update saves one threshold with setting.set and returns to the page, which says what happened:
// the new value, or the refusal and its reason, the old value left as it was (O-13 criterion 2).
func Update(r *web.Request) *web.Response {
	core, caller := services.From(r).Core, frame.Caller(r)
	form, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}
	t, ok := thresholdNamed(form.Key)
	if !ok {
		inertia.Flash(r, "problem", fmt.Sprintf("%q is not a threshold this page sets.", form.Key))
		return web.Redirect("/settings")
	}
	value, problem := parse(t, form.Value)
	reason := strings.TrimSpace(form.Reason)
	if problem == "" && reason == "" {
		problem = "give a reason for the change."
	}
	if problem != "" {
		inertia.Flash(r, "problem", t.label+": "+problem+" The old value stays.")
		return web.Redirect("/settings")
	}
	_, err = core.SetSetting(r.Context(), caller, ops.SettingSetInput{Key: t.key, Value: value, Reason: &reason})
	switch refusal, refused := services.Problem(err); {
	case err == nil:
		inertia.Flash(r, "done", t.label+" is now "+words(t, strings.TrimSpace(form.Value))+".")
	case refused:
		inertia.Flash(r, "problem", t.label+": "+refusal+" The old value stays.")
	default:
		return web.Fail(errors.Join(errors.New(ops.OpSettingSet), err))
	}
	return web.Redirect("/settings")
}

// parse reads the value as entered and returns it as the setting stores it, or the reason it is
// refused: times are whole minutes (stored in seconds), 0 only where it turns a flag off (RF-07).
func parse(t threshold, raw string) (json.RawMessage, string) {
	raw = strings.TrimSpace(raw)
	switch t.unit {
	case UnitMinutes:
		n, err := strconv.ParseInt(raw, 10, 32) // at most about 4,000 years, so n*60 cannot overflow
		switch {
		case err != nil:
			return nil, "must be a whole number of minutes."
		case n < 0:
			return nil, "must not be negative."
		case n == 0 && !t.off:
			return nil, "must be at least 1 minute; only an ageing threshold may be 0 (off)."
		}
		return json.RawMessage(strconv.FormatInt(n*60, 10)), ""
	case UnitAttempts:
		if _, err := strconv.ParseInt(raw, 10, 64); err != nil {
			return nil, "must be a whole number of attempts."
		}
	default:
		if _, err := strconv.ParseFloat(raw, 64); err != nil {
			return nil, "must be a number."
		}
	}
	return json.RawMessage(raw), ""
}

func words(t threshold, raw string) string {
	switch {
	case t.unit == UnitMinutes && t.off && raw == "0":
		return "off"
	case t.unit == UnitMinutes:
		return raw + " min"
	case t.unit == UnitAttempts:
		return raw + " attempts"
	}
	return raw + " times the estimate"
}
