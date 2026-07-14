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

const maxPrometheusBody int64 = 4 << 20

var (
	ErrQueryNotAllowed  = errors.New("prometheus query is not allowed")
	ErrResponseTooLarge = errors.New("prometheus response is too large")
	ErrInvalidResponse  = errors.New("invalid prometheus response")
	ErrUpstreamStatus   = errors.New("prometheus returned non-success status")
	ErrQueryFailed      = errors.New("prometheus query failed")
)

var fixedPromQL = map[string]string{
	"vblog_http_error_ratio":    `sum(rate(vblog_http_requests_total{status=~"5.."}[5m])) / clamp_min(sum(rate(vblog_http_requests_total[5m])), 1e-9)`,
	"vblog_http_p95_seconds":    `histogram_quantile(0.95, sum by (le) (rate(vblog_http_request_duration_seconds_bucket[5m])))`,
	"vblog_release_pending":     `sum(vblog_release_records{status="pending_approval"})`,
	"pipeline_http_error_ratio": `sum(rate(go_pipeline_http_requests_total{status_class="5xx"}[5m])) / clamp_min(sum(rate(go_pipeline_http_requests_total[5m])), 1e-9)`,
	"pipeline_http_p95_seconds": `histogram_quantile(0.95, sum by (le) (rate(go_pipeline_http_request_duration_seconds_bucket[5m])))`,
	"pipeline_run_failure_rate": `sum(rate(go_pipeline_pipeline_runs_finished_total{result="failed"}[15m]))`,
}

type PrometheusQueryResult struct {
	Name string
	Data json.RawMessage
}

type PrometheusClient struct {
	baseURL *url.URL
	http    *http.Client
}

func NewPrometheusClient(rawURL string, client *http.Client) (*PrometheusClient, error) {
	baseURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("parse prometheus url: %w", err)
	}
	if (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" {
		return nil, errors.New("prometheus url must be an absolute http or https URL")
	}
	if baseURL.User != nil {
		return nil, errors.New("prometheus url must not contain credentials")
	}
	if client == nil {
		return nil, errors.New("prometheus http client is required")
	}
	return &PrometheusClient{baseURL: baseURL, http: client}, nil
}

func (c *PrometheusClient) Query(
	ctx context.Context,
	name string,
	at time.Time,
) (PrometheusQueryResult, error) {
	expression, ok := fixedPromQL[name]
	if !ok {
		return PrometheusQueryResult{}, fmt.Errorf("%w: %q", ErrQueryNotAllowed, name)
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

	body, err := io.ReadAll(io.LimitReader(response.Body, maxPrometheusBody+1))
	if err != nil {
		return PrometheusQueryResult{}, fmt.Errorf("read prometheus response: %w", err)
	}
	if int64(len(body)) > maxPrometheusBody {
		return PrometheusQueryResult{}, ErrResponseTooLarge
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if len(body) > 4<<10 {
			body = body[:4<<10]
		}
		return PrometheusQueryResult{}, fmt.Errorf(
			"%w: status=%d body=%q",
			ErrUpstreamStatus,
			response.StatusCode,
			strings.TrimSpace(string(body)),
		)
	}

	var envelope struct {
		Status    string          `json:"status"`
		Data      json.RawMessage `json:"data"`
		ErrorType string          `json:"errorType"`
		Error     string          `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return PrometheusQueryResult{}, fmt.Errorf("%w: decode envelope: %v", ErrInvalidResponse, err)
	}
	if envelope.Status != "success" {
		return PrometheusQueryResult{}, fmt.Errorf(
			"%w: type=%s error=%s",
			ErrQueryFailed,
			envelope.ErrorType,
			envelope.Error,
		)
	}
	var data struct {
		ResultType string            `json:"resultType"`
		Result     []json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(envelope.Data, &data); err != nil || data.ResultType != "vector" || data.Result == nil {
		return PrometheusQueryResult{}, fmt.Errorf("%w: expected vector data", ErrInvalidResponse)
	}
	return PrometheusQueryResult{Name: name, Data: envelope.Data}, nil
}
