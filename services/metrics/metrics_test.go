package metrics_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/services/metrics"
)

func scrape(t *testing.T, reg *metrics.Registry) string {
	t.Helper()
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != metrics.ContentType {
		t.Fatalf("scrape: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	return rec.Body.String()
}

func TestS19_AC2TheExpositionIsPrometheusText(t *testing.T) {
	reg := metrics.NewRegistry()
	c := reg.NewCounter("t_requests_total", "Requests.", "surface", "route")
	c.Inc("api", "/a")
	c.Add(2, "api", "/a")
	c.Inc("page", "say \"hi\"\n\\")
	h := reg.NewHistogram("t_seconds", "Time.", []float64{0.1, 1}, "surface")
	h.Observe(0.05, "api")
	h.Observe(0.5, "api")
	h.Observe(5, "api")
	reg.NewGaugeFunc("t_up", "Up.", func() (float64, bool) { return 1, true })
	reg.NewGaugeFunc("t_missing", "Left out.", func() (float64, bool) { return 7, false })
	reg.NewCounterFunc("t_wait_seconds_total", "Wait.", func() (float64, bool) { return 1.5, true })

	want := `# HELP t_requests_total Requests.
# TYPE t_requests_total counter
t_requests_total{surface="api",route="/a"} 3
t_requests_total{surface="page",route="say \"hi\"\n\\"} 1
# HELP t_seconds Time.
# TYPE t_seconds histogram
t_seconds_bucket{surface="api",le="0.1"} 1
t_seconds_bucket{surface="api",le="1"} 2
t_seconds_bucket{surface="api",le="+Inf"} 3
t_seconds_sum{surface="api"} 5.55
t_seconds_count{surface="api"} 3
# HELP t_up Up.
# TYPE t_up gauge
t_up 1
# HELP t_missing Left out.
# TYPE t_missing gauge
# HELP t_wait_seconds_total Wait.
# TYPE t_wait_seconds_total counter
t_wait_seconds_total 1.5
`
	if got := scrape(t, reg); got != want {
		t.Errorf("exposition:\n%s\nwant:\n%s", got, want)
	}
	if c.Value("api", "/a") != 3 || c.Value("api", "/b") != 0 || h.Count("api") != 3 || h.Count("page") != 0 {
		t.Error("Value or Count disagree with what was recorded")
	}
	if !reg.Has("t_up") || reg.Has("t_nothing") {
		t.Error("Has")
	}
}

func TestTheRegistryRefusesMisuse(t *testing.T) {
	cases := map[string]func(reg *metrics.Registry){
		"a name twice": func(reg *metrics.Registry) {
			reg.NewCounter("x_total", "x")
			reg.NewCounter("x_total", "x")
		},
		"wrong label count": func(reg *metrics.Registry) { reg.NewCounter("y_total", "y", "a").Inc() },
		"a counter going down": func(reg *metrics.Registry) {
			reg.NewCounter("z_total", "z").Add(-1)
		},
		"buckets out of order": func(reg *metrics.Registry) { reg.NewHistogram("h", "h", []float64{1, 0.5}) },
		"no buckets":           func(reg *metrics.Registry) { reg.NewHistogram("h", "h", nil) },
	}
	for name, misuse := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()
			misuse(metrics.NewRegistry())
		})
	}
}

func TestTheHandlerAnswersOnlyReads(t *testing.T) {
	rec := httptest.NewRecorder()
	metrics.NewRegistry().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/metrics", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST: %d %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestStatusClass(t *testing.T) {
	for status, want := range map[int]string{200: "2xx", 204: "2xx", 302: "3xx", 404: "4xx", 500: "5xx", 503: "5xx"} {
		if got := metrics.StatusClass(status); got != want {
			t.Errorf("%d: %s, want %s", status, got, want)
		}
	}
}

func TestS19_AC2TheListenerServesOnItsOwnAddressUntilTheContextEnds(t *testing.T) {
	reg := metrics.NewRegistry()
	reg.NewGaugeFunc("t_up", "Up.", func() (float64, bool) { return 1, true })
	ctx, cancel := context.WithCancel(context.Background())
	addr, err := metrics.Listen(ctx, "127.0.0.1:0", reg)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	get := func(path string) (int, string) {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr.String()+path, nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, body := get(metrics.Path); code != http.StatusOK || !strings.Contains(body, "t_up 1") {
		t.Errorf("GET /metrics: %d %q", code, body)
	}
	if code, _ := get("/up"); code != http.StatusNotFound {
		t.Errorf("the listener serves only /metrics; /up gave %d", code)
	}
	cancel()
	client.CloseIdleConnections()
	if _, err := metrics.Listen(context.Background(), addr.String()+"x", reg); err == nil {
		t.Error("a bad address was accepted")
	}
}

func TestALabelledGaugeIsReadAtScrapeAndLeftOutWhenUnread(t *testing.T) {
	reg := metrics.NewRegistry()
	ok := true
	reg.NewLabelledGaugeFunc("t_tasks", "Tasks.", "status", func() (map[string]float64, bool) {
		return map[string]float64{"ready": 2, "done": 0}, ok
	})
	scrape := func() string {
		var b strings.Builder
		reg.WriteTo(&b)
		return b.String()
	}
	want := "# HELP t_tasks Tasks.\n# TYPE t_tasks gauge\nt_tasks{status=\"done\"} 0\nt_tasks{status=\"ready\"} 2\n"
	if got := scrape(); got != want {
		t.Errorf("scrape:\n%s\nwant:\n%s", got, want)
	}
	ok = false
	if got := scrape(); strings.Contains(got, "t_tasks{") {
		t.Errorf("an unread family still has samples:\n%s", got)
	}
}
