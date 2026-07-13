package observability

import (
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"strconv"
	"time"
)

type Metrics struct {
	Registry        *prometheus.Registry
	HTTPRequests    *prometheus.CounterVec
	HTTPDuration    *prometheus.HistogramVec
	RunningJobs     prometheus.Gauge
	RunningReleases prometheus.Gauge
	AuditDropped    prometheus.Gauge
	RefreshErrors   prometheus.Counter
	RefreshSuccess  prometheus.Gauge
}

func New(app, env string) *Metrics {
	registry := prometheus.NewRegistry()
	m := &Metrics{Registry: registry, HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "vblog_http_requests_total", Help: "Completed HTTP requests."}, []string{"method", "route", "status"}), HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "vblog_http_request_duration_seconds", Help: "HTTP request latency.", Buckets: prometheus.DefBuckets}, []string{"method", "route"}), RunningJobs: prometheus.NewGauge(prometheus.GaugeOpts{Name: "vblog_job_running", Help: "Current running jobs."}), RunningReleases: prometheus.NewGauge(prometheus.GaugeOpts{Name: "vblog_release_running", Help: "Current deploying releases."}), AuditDropped: prometheus.NewGauge(prometheus.GaugeOpts{Name: "vblog_audit_dropped", Help: "Best-effort audit events dropped since this process started."}), RefreshErrors: prometheus.NewCounter(prometheus.CounterOpts{Name: "vblog_business_metrics_refresh_errors_total", Help: "Business metrics refresh failures."}), RefreshSuccess: prometheus.NewGauge(prometheus.GaugeOpts{Name: "vblog_business_metrics_last_success_unixtime", Help: "Unix timestamp of the last successful business metrics refresh."})}
	registry.MustRegister(m.HTTPRequests, m.HTTPDuration, m.RunningJobs, m.RunningReleases, m.AuditDropped, m.RefreshErrors, m.RefreshSuccess, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "vblog_build_info", Help: "Application identity, always 1.", ConstLabels: prometheus.Labels{"app": app, "env": env}}, func() float64 { return 1 }))
	return m
}
func (m *Metrics) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		startedAt := time.Now()
		method := c.Request.Method
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		m.HTTPRequests.WithLabelValues(method, route, strconv.Itoa(c.Writer.Status())).Inc()
		m.HTTPDuration.WithLabelValues(method, route).Observe(time.Since(startedAt).Seconds())
	}
}
func (m *Metrics) Handler() gin.HandlerFunc {
	return gin.WrapH(promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{}))
}
