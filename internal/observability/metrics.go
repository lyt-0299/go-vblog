package observability

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	dto "github.com/prometheus/client_model/go"

	"vblog-stage1-book-api/internal/release"
)

var releaseMetricStatuses = []string{
	release.StatusPendingApproval,
	release.StatusApproved,
	release.StatusSubmitted,
	release.StatusRejected,
}

// Metrics owns Vblog's private registry and all collectors registered in it.
type Metrics struct {
	Registry       *prometheus.Registry
	HTTPRequests   *prometheus.CounterVec
	HTTPDuration   *prometheus.HistogramVec
	ReleaseRecords *prometheus.GaugeVec
	RefreshErrors  prometheus.Counter
	RefreshSuccess prometheus.Gauge
}

func New(app, env string, dropped func() uint64) (*Metrics, error) {
	if dropped == nil {
		return nil, errors.New("audit dropped counter is required")
	}

	registry := prometheus.NewRegistry()
	metrics := &Metrics{
		Registry: registry,
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "vblog_http_requests_total",
			Help: "Completed HTTP requests grouped by method, route template and status.",
		}, []string{"method", "route", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "vblog_http_request_duration_seconds",
			Help:    "HTTP handler duration in seconds grouped by method and route template.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"method", "route"}),
		ReleaseRecords: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "vblog_release_records",
			Help: "Current Vblog release records grouped by local lifecycle state.",
		}, []string{"status"}),
		RefreshErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "vblog_business_metrics_refresh_errors_total",
			Help: "Release metric refresh failures.",
		}),
		RefreshSuccess: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "vblog_business_metrics_last_success_unixtime",
			Help: "Unix timestamp of the last successful release metric refresh.",
		}),
	}

	auditDropped := prometheus.NewCounterFunc(prometheus.CounterOpts{
		Name: "vblog_audit_dropped_total",
		Help: "Best-effort audit events dropped since this process started.",
	}, func() float64 {
		return float64(dropped())
	})
	buildInfo := prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name:        "vblog_build_info",
		Help:        "Application identity, always 1.",
		ConstLabels: prometheus.Labels{"app": app, "env": env},
	}, func() float64 { return 1 })

	registry.MustRegister(
		metrics.HTTPRequests,
		metrics.HTTPDuration,
		metrics.ReleaseRecords,
		metrics.RefreshErrors,
		metrics.RefreshSuccess,
		auditDropped,
		buildInfo,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return metrics, nil
}

func (m *Metrics) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Scrapes are control-plane traffic. Counting them would create an artificial
		// request pulse at every scrape interval.
		if c.Request.URL.Path == "/metrics" {
			c.Next()
			return
		}

		startedAt := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		m.HTTPRequests.WithLabelValues(
			c.Request.Method,
			route,
			strconv.Itoa(c.Writer.Status()),
		).Inc()
		m.HTTPDuration.WithLabelValues(
			c.Request.Method,
			route,
		).Observe(time.Since(startedAt).Seconds())
	}
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{
		ErrorHandling: promhttp.HTTPErrorOnError,
	})
}

// SetReleaseStates publishes only the four Vblog-owned release states. Missing
// states become zero; unknown database values never create an unbounded label.
func (m *Metrics) SetReleaseStates(counts map[string]int64) {
	for _, status := range releaseMetricStatuses {
		m.ReleaseRecords.WithLabelValues(status).Set(float64(counts[status]))
	}
}

// Gather is exposed for precise tests; production scrapes use Handler.
func (m *Metrics) Gather() ([]*dto.MetricFamily, error) {
	return m.Registry.Gather()
}
