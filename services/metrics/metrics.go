// Package metrics is Ergon's own small Prometheus text exposition (10#7, D-38): counters,
// histograms and values read at scrape time, each with fixed label names, served on a listener
// of its own that is never routed publicly. It uses the standard library only (W1-16a): the
// handful of series phase 1 needs does not justify a client library.
package metrics

import (
	"bufio"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Registry holds metric families in the order they were registered.
type Registry struct {
	mu       sync.Mutex
	families []family
	names    map[string]bool
}

type family interface {
	name() string
	write(w *bufio.Writer)
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{names: map[string]bool{}}
}

func (r *Registry) add(f family) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.names[f.name()] {
		panic("metrics: " + f.name() + " is registered twice")
	}
	r.names[f.name()] = true
	r.families = append(r.families, f)
}

// Has reports whether a family of that name is registered.
func (r *Registry) Has(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.names[name]
}

// ContentType is the text exposition format's media type.
const ContentType = "text/plain; version=0.0.4; charset=utf-8"

// Handler serves the registry's families in the text exposition format.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", ContentType)
		r.WriteTo(w)
	})
}

// WriteTo writes every family to w.
func (r *Registry) WriteTo(w interface{ Write([]byte) (int, error) }) {
	r.mu.Lock()
	families := append([]family(nil), r.families...)
	r.mu.Unlock()
	bw := bufio.NewWriter(w)
	for _, f := range families {
		f.write(bw)
	}
	_ = bw.Flush() // a scraper that went away is not an error worth a log line
}

// header writes the HELP and TYPE lines of a family.
func header(w *bufio.Writer, name, help, kind string) {
	_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, strings.ReplaceAll(help, "\n", " "), name, kind)
}

// labelString renders {a="x",b="y"}, or "" when there are no labels.
func labelString(names, values []string) string {
	if len(names) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, n := range names {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(n)
		b.WriteString("=\"")
		b.WriteString(escape(values[i]))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}

func escape(v string) string {
	return strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(v)
}

func formatFloat(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// key joins label values into a map key; values never hold the separator byte 0.
func key(values []string) string {
	return strings.Join(values, "\x00")
}

func checkLabels(name string, names, values []string) {
	if len(values) != len(names) {
		panic(fmt.Sprintf("metrics: %s takes %d label values, got %d", name, len(names), len(values)))
	}
}

// Counter is a family of monotonically increasing values, one per label set.
type Counter struct {
	fname, help string
	labels      []string
	mu          sync.Mutex
	values      map[string]*sample
}

type sample struct {
	labels []string
	value  float64
}

// NewCounter registers a counter family on r.
func (r *Registry) NewCounter(name, help string, labels ...string) *Counter {
	c := &Counter{fname: name, help: help, labels: labels, values: map[string]*sample{}}
	r.add(c)
	return c
}

// Inc adds one to the series of the label values.
func (c *Counter) Inc(labelValues ...string) { c.Add(1, labelValues...) }

// Add adds v (which must not be negative) to the series of the label values.
func (c *Counter) Add(v float64, labelValues ...string) {
	checkLabels(c.fname, c.labels, labelValues)
	if v < 0 {
		panic("metrics: " + c.fname + " is a counter and cannot go down")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k := key(labelValues)
	s, ok := c.values[k]
	if !ok {
		s = &sample{labels: append([]string(nil), labelValues...)}
		c.values[k] = s
	}
	s.value += v
}

// Value returns the series' current value (for tests).
func (c *Counter) Value(labelValues ...string) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.values[key(labelValues)]; ok {
		return s.value
	}
	return 0
}

func (c *Counter) name() string { return c.fname }

func (c *Counter) write(w *bufio.Writer) {
	header(w, c.fname, c.help, "counter")
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range sortedKeys(c.values) {
		s := c.values[k]
		_, _ = fmt.Fprintf(w, "%s%s %s\n", c.fname, labelString(c.labels, s.labels), formatFloat(s.value))
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Func is a value read when the registry is scraped: a gauge, or a counter kept elsewhere (the
// database pool's wait time). When read reports false, the series is left out of that scrape.
type Func struct {
	fname, help, kind string
	read              func() (float64, bool)
}

// NewGaugeFunc registers a gauge read at scrape time.
func (r *Registry) NewGaugeFunc(name, help string, read func() (float64, bool)) {
	r.add(&Func{fname: name, help: help, kind: "gauge", read: read})
}

// NewCounterFunc registers a counter whose value is kept elsewhere and read at scrape time.
func (r *Registry) NewCounterFunc(name, help string, read func() (float64, bool)) {
	r.add(&Func{fname: name, help: help, kind: "counter", read: read})
}

func (f *Func) name() string { return f.fname }

func (f *Func) write(w *bufio.Writer) {
	header(w, f.fname, f.help, f.kind)
	if v, ok := f.read(); ok {
		_, _ = fmt.Fprintf(w, "%s %s\n", f.fname, formatFloat(v))
	}
}

// LabelledFunc is a gauge family with one label whose values are all read at scrape time (the
// tasks by status). When read reports false, the family has no samples in that scrape.
type LabelledFunc struct {
	fname, help, label string
	read               func() (map[string]float64, bool)
}

// NewLabelledGaugeFunc registers a one-label gauge family read at scrape time; read returns the
// value of each label value. Label values must come from a fixed set (10#7: no ids in labels).
func (r *Registry) NewLabelledGaugeFunc(name, help, label string, read func() (map[string]float64, bool)) {
	r.add(&LabelledFunc{fname: name, help: help, label: label, read: read})
}

func (f *LabelledFunc) name() string { return f.fname }

func (f *LabelledFunc) write(w *bufio.Writer) {
	header(w, f.fname, f.help, "gauge")
	values, ok := f.read()
	if !ok {
		return
	}
	names := []string{f.label}
	for _, k := range sortedKeys(values) {
		_, _ = fmt.Fprintf(w, "%s%s %s\n", f.fname, labelString(names, []string{k}), formatFloat(values[k]))
	}
}

// Histogram is a family of bucketed observations, one histogram per label set.
type Histogram struct {
	fname, help string
	labels      []string
	buckets     []float64
	mu          sync.Mutex
	values      map[string]*histogram
}

type histogram struct {
	labels []string
	counts []uint64 // per bucket, not cumulative
	count  uint64
	sum    float64
}

// LatencyBuckets are the HTTP latency buckets, in seconds.
var LatencyBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10} //nolint:gochecknoglobals // a read-only table of bucket bounds

// NewHistogram registers a histogram family on r; buckets are upper bounds in increasing order.
func (r *Registry) NewHistogram(name, help string, buckets []float64, labels ...string) *Histogram {
	if !sort.Float64sAreSorted(buckets) || len(buckets) == 0 {
		panic("metrics: " + name + " needs buckets in increasing order")
	}
	h := &Histogram{fname: name, help: help, labels: labels, buckets: buckets, values: map[string]*histogram{}}
	r.add(h)
	return h
}

// Observe records v in the histogram of the label values.
func (h *Histogram) Observe(v float64, labelValues ...string) {
	checkLabels(h.fname, h.labels, labelValues)
	h.mu.Lock()
	defer h.mu.Unlock()
	k := key(labelValues)
	s, ok := h.values[k]
	if !ok {
		s = &histogram{labels: append([]string(nil), labelValues...), counts: make([]uint64, len(h.buckets))}
		h.values[k] = s
	}
	for i, le := range h.buckets {
		if v <= le {
			s.counts[i]++
			break
		}
	}
	s.count++
	s.sum += v
}

// Count returns how many observations the label values' histogram holds (for tests).
func (h *Histogram) Count(labelValues ...string) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s, ok := h.values[key(labelValues)]; ok {
		return s.count
	}
	return 0
}

func (h *Histogram) name() string { return h.fname }

func (h *Histogram) write(w *bufio.Writer) {
	header(w, h.fname, h.help, "histogram")
	h.mu.Lock()
	defer h.mu.Unlock()
	names := append(append([]string(nil), h.labels...), "le")
	for _, k := range sortedKeys(h.values) {
		s := h.values[k]
		var cumulative uint64
		for i, le := range h.buckets {
			cumulative += s.counts[i]
			_, _ = fmt.Fprintf(w, "%s_bucket%s %d\n", h.fname, labelString(names, append(append([]string(nil), s.labels...), formatFloat(le))), cumulative)
		}
		_, _ = fmt.Fprintf(w, "%s_bucket%s %d\n", h.fname, labelString(names, append(append([]string(nil), s.labels...), "+Inf")), s.count)
		ls := labelString(h.labels, s.labels)
		_, _ = fmt.Fprintf(w, "%s_sum%s %s\n%s_count%s %d\n", h.fname, ls, formatFloat(s.sum), h.fname, ls, s.count)
	}
}
