package observability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var fixedPromQL = map[string]string{
	"http_error_ratio": `sum(rate(vblog_http_requests_total{status=~"5.."}[5m])) / clamp_min(sum(rate(vblog_http_requests_total[5m])), 1e-9)`,
	"http_p95_seconds": `histogram_quantile(0.95, sum by (le) (rate(vblog_http_request_duration_seconds_bucket[5m])))`,
	"running_jobs":     `vblog_job_running`,
	"running_releases": `vblog_release_running`,
}

type PrometheusQueryResult struct {
	Name   string          `json:"name"`
	PromQL string          `json:"promql"`
	Data   json.RawMessage `json:"data"`
}

type PrometheusClient struct {
	baseURL *url.URL
	http    *http.Client
}

func NewPrometheusClient(rawURL string, client *http.Client) (*PrometheusClient, error) {
	baseURL, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return nil, fmt.Errorf("invalid prometheus url: %w", err)
	}
	if client == nil {
		return nil, errors.New("prometheus http client is required")
	}
	return &PrometheusClient{baseURL: baseURL, http: client}, nil
}

func (c *PrometheusClient) Query(ctx context.Context, name string, at time.Time) (PrometheusQueryResult, error) {
	expression, ok := fixedPromQL[name]
	if !ok {
		return PrometheusQueryResult{}, fmt.Errorf("prometheus query %q is not allowed", name)
	}
	endpoint := *c.baseURL
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/api/v1/query"
	query := endpoint.Query()
	query.Set("query", expression)
	if !at.IsZero() {
		query.Set("time", at.UTC().Format(time.RFC3339Nano))
	}
	endpoint.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return PrometheusQueryResult{}, fmt.Errorf("build prometheus query: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return PrometheusQueryResult{}, fmt.Errorf("query prometheus: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return PrometheusQueryResult{}, fmt.Errorf("read prometheus response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if len(body) > 4<<10 {
			body = body[:4<<10]
		}
		return PrometheusQueryResult{}, fmt.Errorf("prometheus status=%d body=%q", response.StatusCode, strings.TrimSpace(string(body)))
	}
	var envelope struct {
		Status    string          `json:"status"`
		Data      json.RawMessage `json:"data"`
		ErrorType string          `json:"errorType"`
		Error     string          `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return PrometheusQueryResult{}, fmt.Errorf("decode prometheus response: %w", err)
	}
	if envelope.Status != "success" {
		return PrometheusQueryResult{}, fmt.Errorf("prometheus query failed type=%s error=%s", envelope.ErrorType, envelope.Error)
	}
	return PrometheusQueryResult{Name: name, PromQL: expression, Data: envelope.Data}, nil
}
