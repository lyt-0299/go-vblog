package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type HTTPStatusError struct {
	StatusCode int
}

func (e HTTPStatusError) Error() string {
	return fmt.Sprintf("collector returned HTTP %d", e.StatusCode)
}

type HTTPCollector struct {
	client  *http.Client
	maxBody int64
	clock   func() time.Time
}

var _ Collector = (*HTTPCollector)(nil)

func NewHTTPCollector(client *http.Client, maxBody int64) (*HTTPCollector, error) {
	if client == nil {
		return nil, fmt.Errorf("http client is required")
	}
	if maxBody < 1 {
		return nil, fmt.Errorf("max response body must be positive")
	}
	return &HTTPCollector{client: client, maxBody: maxBody, clock: time.Now}, nil
}

func NewDefaultHTTPClient() *http.Client {
	// Clone 避免修改全局 DefaultTransport；同一个 Client 由整个应用复用连接池。
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 100
	transport.MaxIdleConnsPerHost = 10
	transport.IdleConnTimeout = 90 * time.Second
	transport.ResponseHeaderTimeout = 3 * time.Second
	return &http.Client{Transport: transport, Timeout: 5 * time.Second}
}

func (c *HTTPCollector) Collect(ctx context.Context, target Target) (Observation, error) {
	started := c.clock()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
	if err != nil {
		return Observation{}, fmt.Errorf("create collector request: %w", err)
	}
	request.Header.Set("Accept", "application/json")

	response, err := c.client.Do(request)
	if err != nil {
		return Observation{}, fmt.Errorf("call collector endpoint: %w", err)
	}
	defer response.Body.Close()

	// 多读 1 字节才能区分“刚好达到上限”和“实际超过上限”。
	body, err := io.ReadAll(io.LimitReader(response.Body, c.maxBody+1))
	if err != nil {
		return Observation{}, fmt.Errorf("read collector response: %w", err)
	}
	if int64(len(body)) > c.maxBody {
		return Observation{}, fmt.Errorf("collector response exceeds %d bytes", c.maxBody)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return Observation{}, HTTPStatusError{StatusCode: response.StatusCode}
	}

	var payload struct {
		State string  `json:"state"`
		Value float64 `json:"value"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return Observation{}, fmt.Errorf("decode collector response: %w", err)
	}
	if payload.State == "" {
		return Observation{}, fmt.Errorf("collector response state is required")
	}
	capturedAt := c.clock()
	return Observation{
		TargetID:   target.ID,
		State:      payload.State,
		Value:      payload.Value,
		Latency:    capturedAt.Sub(started),
		CapturedAt: capturedAt.UTC(),
	}, nil
}
