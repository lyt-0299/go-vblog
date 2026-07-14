package observability

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"time"
)

var overviewQueryNames = []string{
	"vblog_http_error_ratio",
	"vblog_http_p95_seconds",
	"vblog_release_pending",
	"pipeline_http_error_ratio",
	"pipeline_http_p95_seconds",
	"pipeline_run_failure_rate",
}

type QueryClient interface {
	Query(context.Context, string, time.Time) (PrometheusQueryResult, error)
}

type Panel struct {
	Name   string          `json:"name"`
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type Overview struct {
	GeneratedAt time.Time        `json:"generated_at"`
	Partial     bool             `json:"partial"`
	Panels      map[string]Panel `json:"panels"`
}

type Service struct {
	client       QueryClient
	queryTimeout time.Duration
	log          *slog.Logger
	now          func() time.Time
}

func NewService(client QueryClient, queryTimeout time.Duration, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		client: client, queryTimeout: queryTimeout, log: log, now: time.Now,
	}
}

func (s *Service) Overview(ctx context.Context) Overview {
	results := make(chan Panel, len(overviewQueryNames))
	for _, name := range overviewQueryNames {
		name := name
		go func() {
			queryCtx, cancel := context.WithTimeout(ctx, s.queryTimeout)
			defer cancel()
			result, err := s.client.Query(queryCtx, name, time.Time{})
			results <- s.panelFromResult(name, result, err)
		}()
	}

	overview := Overview{
		GeneratedAt: s.now().UTC(),
		Panels:      make(map[string]Panel, len(overviewQueryNames)),
	}
	failures := 0
	for range overviewQueryNames {
		panel := <-results
		overview.Panels[panel.Name] = panel
		if panel.Status == "error" {
			failures++
		}
	}
	overview.Partial = failures > 0 && failures < len(overviewQueryNames)
	return overview
}

func (s *Service) panelFromResult(
	name string,
	result PrometheusQueryResult,
	err error,
) Panel {
	if err != nil {
		code := publicQueryError(err)
		if !errors.Is(err, context.Canceled) {
			s.log.Warn("prometheus overview query failed", "query", name, "error", err)
		}
		return Panel{Name: name, Status: "error", Error: code}
	}
	var data struct {
		Result []json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(result.Data, &data); err != nil {
		s.log.Warn("prometheus overview result is invalid", "query", name, "error", err)
		return Panel{Name: name, Status: "error", Error: "invalid_response"}
	}
	status := "ready"
	if len(data.Result) == 0 {
		status = "empty"
	}
	return Panel{Name: name, Status: status, Data: result.Data}
}

func publicQueryError(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, ErrResponseTooLarge):
		return "response_too_large"
	case errors.Is(err, ErrInvalidResponse):
		return "invalid_response"
	case errors.Is(err, ErrQueryNotAllowed):
		return "query_not_allowed"
	case errors.Is(err, ErrQueryFailed):
		return "query_error"
	}
	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		return "timeout"
	}
	return "unavailable"
}
