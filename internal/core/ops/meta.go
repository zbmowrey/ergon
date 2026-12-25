package ops

import (
	"context"
	"encoding/json"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpMetaDescribe says what is valid (02#16.3), on REST and MCP.
const OpMetaDescribe = "meta.describe"

// APIVersion is the version the API's path names (04#1).
const APIVersion = "v1"

// Meta is meta.describe's answer: the enums, the task's fields with their rules, every limit and
// every setting with its value, so an agent learns what is valid in one read (S-08 criterion 4).
type Meta struct {
	APIVersion string               `json:"api_version"`
	Enums      map[string][]string  `json:"enums"`
	Fields     map[string]FieldRule `json:"fields"`
	Limits     map[string]LimitRule `json:"limits"`
	Settings   []SettingValue       `json:"settings"`
	Rules      []TransitionRule     `json:"rules"`
}

// TransitionRule is a row of the transition table (02#13.3): the operation that moves a task
// from one of From to one of To, the capabilities that may call it, and whether ending someone
// else's attempt needs force.
type TransitionRule struct {
	ID        string   `json:"id"`
	Operation string   `json:"operation"`
	From      []string `json:"from"`
	To        []string `json:"to"`
	Who       []string `json:"who"`
	Force     bool     `json:"force"`
}

// FieldRule is one field of the task's table (P2-j): its section of 02#4, kind, enum or entity,
// null rule, writers ([] for Ergon's own), bounds and default.
type FieldRule struct {
	Section string   `json:"section"`
	Kind    string   `json:"kind"`
	Of      *string  `json:"of"`
	Null    string   `json:"null"`
	Writers []string `json:"writers"`
	Min     *int64   `json:"min"`
	Max     *int64   `json:"max"`
	Default any      `json:"default"`
}

// LimitRule is a limit's value, the unit it counts in and the rule that sets it.
type LimitRule struct {
	Value int64  `json:"value"`
	Unit  string `json:"unit"`
	Rule  string `json:"rule"`
}

// SettingValue is a setting with its value now: the default until setting.set changes it, and
// then when it did (updated_at, else null).
type SettingValue struct {
	Key       string          `json:"key"`
	Kind      string          `json:"kind"`
	Value     json.RawMessage `json:"value"`
	Default   any             `json:"default"`
	Min       float64         `json:"min"`
	Max       *float64        `json:"max"` // null: no upper bound
	Values    []string        `json:"values"`
	Doc       string          `json:"doc"`
	UpdatedAt *time.Time      `json:"updated_at"`
}

// DescribeMeta is meta.describe: read by any actor, from the domain's tables and the settings set.
func (c *Core) DescribeMeta(ctx context.Context, caller domain.Caller) (Meta, error) {
	return read(ctx, c, caller, OpMetaDescribe, func(ctx context.Context) (Meta, error) {
		settings, err := c.settingValues(ctx)
		if err != nil {
			return Meta{}, err
		}
		m := Meta{
			APIVersion: APIVersion, Enums: map[string][]string{}, Fields: map[string]FieldRule{},
			Limits: map[string]LimitRule{}, Settings: settings,
		}
		for _, e := range domain.Enums() {
			m.Enums[e.Name] = append([]string{}, e.Values...)
		}
		for _, f := range domain.TaskFields() {
			m.Fields[f.Name] = fieldRule(f)
		}
		for _, l := range domain.Limits() {
			m.Limits[l.Name] = LimitRule{Value: l.Value, Unit: l.Unit, Rule: l.Rule}
		}
		for _, t := range domain.Transitions() {
			m.Rules = append(m.Rules, TransitionRule{
				ID: t.ID, Operation: t.Op, From: words(t.From), To: words(t.To), Who: words(t.Who), Force: t.Force,
			})
		}
		return m, nil
	})
}

// words is a list of an enum's values as text; the empty status of a task not yet filed (T-01's
// from) is left out.
func words[T ~string](vs []T) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		if v != "" {
			out = append(out, string(v))
		}
	}
	return out
}

// settingValues is every setting of domain.Settings with its value now.
func (c *Core) settingValues(ctx context.Context) ([]SettingValue, error) {
	set, err := c.storedSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SettingValue, 0, len(domain.Settings()))
	for _, d := range domain.Settings() {
		out = append(out, settingValue(d, set))
	}
	return out, nil
}

// storedSettings is every setting that was set, by key.
func (c *Core) storedSettings(ctx context.Context) (map[string]StoredSetting, error) {
	stored, err := c.ports.Settings.Settings(ctx)
	set := make(map[string]StoredSetting, len(stored))
	for _, s := range stored {
		set[s.Key] = s
	}
	return set, err
}

func settingValue(d domain.SettingDef, set map[string]StoredSetting) SettingValue {
	def, err := json.Marshal(d.Default)
	if err != nil {
		panic("ops: a setting's default has no JSON form: " + d.Key) // the defaults are the domain's numbers and strings
	}
	v := SettingValue{
		Key: d.Key, Kind: string(d.Kind), Value: def, Default: d.Default, Min: d.Min,
		Values: append([]string{}, d.Values...), Doc: d.Doc,
	}
	if d.Max != 0 {
		v.Max = &d.Max
	}
	if s, ok := set[d.Key]; ok {
		at := s.UpdatedAt
		v.Value, v.UpdatedAt = s.Value, &at
	}
	return v
}

func fieldRule(f domain.Field) FieldRule {
	r := FieldRule{Section: f.Section, Kind: string(f.Kind), Null: string(f.Null), Writers: []string{}, Default: f.Default}
	if f.Of != "" {
		r.Of = &f.Of
	}
	for _, w := range []struct {
		bit  domain.Writer
		name string
	}{{domain.WriterProducer, "producer"}, {domain.WriterConsumer, "consumer"}, {domain.WriterObserver, "observer"}} {
		if f.Writers&w.bit != 0 {
			r.Writers = append(r.Writers, w.name)
		}
	}
	if f.Kind == domain.KindInt {
		r.Min = &f.Min
	}
	if f.Max != 0 {
		r.Max = &f.Max
	}
	return r
}
