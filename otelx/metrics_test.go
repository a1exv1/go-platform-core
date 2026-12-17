package otelx

import (
	"context"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

var update = flag.Bool("update", false, "перезаписать golden-файлы")

func scrape(t *testing.T, tel *Telemetry) string {
	t.Helper()
	rec := httptest.NewRecorder()
	tel.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics = %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	return string(body)
}

func TestPrometheusHandler(t *testing.T) {
	tel := setup(t, Config{TracesExporter: "none", MetricsExporter: "prometheus"})
	body := scrape(t, tel)
	for _, want := range []string{"go_goroutine_count", "process_cpu_seconds_total", "target_info"} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics lacks %s", want)
		}
	}
}

func TestNoGoCollectorDuplication(t *testing.T) {
	tel := setup(t, Config{TracesExporter: "none", MetricsExporter: "prometheus"})
	if body := scrape(t, tel); strings.Contains(body, "go_memstats_") {
		t.Error("client_golang Go collector must not be registered: duplicates OTel runtime metrics")
	}
}

func TestPrometheusNameTranslationGolden(t *testing.T) {
	tel := setup(t, Config{TracesExporter: "none", MetricsExporter: "prometheus"})
	m := tel.MeterProvider().Meter("golden")
	ctx := t.Context()

	h, _ := m.Float64Histogram("platform.pg.pool.acquire.duration", metric.WithUnit("s"))
	h.Record(ctx, 0.01)
	c, _ := m.Int64Counter("platform.test.requests", metric.WithUnit("{request}"))
	c.Add(ctx, 1)
	u, _ := m.Int64UpDownCounter("platform.test.active", metric.WithUnit("1"))
	u.Add(ctx, 1)

	re := regexp.MustCompile(`(?m)^# TYPE (platform_\S+) (\S+)$`)
	var lines []string
	for _, mm := range re.FindAllStringSubmatch(scrape(t, tel), -1) {
		lines = append(lines, mm[1]+" "+mm[2])
	}
	slices.Sort(lines)
	got := strings.Join(lines, "\n") + "\n"

	const golden = "testdata/prometheus-names.golden"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("Prometheus names changed (dashboards will break):\n got:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(got, "platform_pg_pool_acquire_duration_seconds histogram") {
		t.Error("spec example name missing")
	}
}

// fakeMetricExporter запоминает выгруженные метрики.
type fakeMetricExporter struct {
	mu      sync.Mutex
	metrics []string
}

func (e *fakeMetricExporter) Temporality(k sdkmetric.InstrumentKind) metricdata.Temporality {
	return sdkmetric.DefaultTemporalitySelector(k)
}

func (e *fakeMetricExporter) Aggregation(k sdkmetric.InstrumentKind) sdkmetric.Aggregation {
	return sdkmetric.DefaultAggregationSelector(k)
}

func (e *fakeMetricExporter) Export(_ context.Context, rm *metricdata.ResourceMetrics) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			e.metrics = append(e.metrics, m.Name)
		}
	}
	return nil
}

func (e *fakeMetricExporter) ForceFlush(context.Context) error { return nil }
func (e *fakeMetricExporter) Shutdown(context.Context) error   { return nil }

func TestOTLPMetrics(t *testing.T) {
	exp := &fakeMetricExporter{}
	tel := setup(t, Config{TracesExporter: "none", MetricsExporter: "otlp"}, WithMetricExporter(exp))
	c, _ := tel.MeterProvider().Meter("t").Int64Counter("platform.test.requests")
	c.Add(t.Context(), 1)
	if code := status(t, tel.MetricsHandler()); code != http.StatusNotFound {
		t.Errorf("MetricsHandler = %d, want 404 for otlp", code)
	}
	if err := tel.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	exp.mu.Lock()
	defer exp.mu.Unlock()
	if !slices.Contains(exp.metrics, "platform.test.requests") {
		t.Errorf("exported metrics = %v", exp.metrics)
	}
}

func TestMetricsNone(t *testing.T) {
	tel := setup(t, Config{TracesExporter: "none", MetricsExporter: "none"})
	if code := status(t, tel.MetricsHandler()); code != http.StatusNotFound {
		t.Errorf("MetricsHandler = %d, want 404", code)
	}
}
