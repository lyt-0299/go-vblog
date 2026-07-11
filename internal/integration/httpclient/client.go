package httpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

var (
	ErrUnauthorized = errors.New("provider unauthorized")
	ErrRateLimited  = errors.New("provider rate limited")
	ErrUnavailable  = errors.New("provider unavailable")
)

// Client is a reusable outbound HTTP adapter for operations-platform integrations.
type Client struct {
	httpClient *http.Client
	baseURL    *url.URL
	maxBody    int64
}

func New(rawURL string, timeout time.Duration) (*Client, error) {
	baseURL, err := url.Parse(rawURL)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return nil, fmt.Errorf("invalid provider base URL")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("timeout must be positive")
	}
	return &Client{
		httpClient: &http.Client{Timeout: timeout},
		baseURL:    baseURL,
		maxBody:    1 << 20,
	}, nil
}

// GetJSON performs an idempotent GET and decodes a size-limited JSON response.
func (c *Client) GetJSON(ctx context.Context, path string, output any) error {
	endpoint := c.baseURL.JoinPath(path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return fmt.Errorf("build provider request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call provider: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrUnauthorized
	case resp.StatusCode == http.StatusTooManyRequests:
		return ErrRateLimited
	case resp.StatusCode >= http.StatusInternalServerError:
		return ErrUnavailable
	case resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices:
		return fmt.Errorf("unexpected provider status %d", resp.StatusCode)
	}

	reader := io.LimitReader(resp.Body, c.maxBody+1)
	payload, err := io.ReadAll(reader)
	if err != nil {
		return fmt.Errorf("read provider response: %w", err)
	}
	if int64(len(payload)) > c.maxBody {
		return fmt.Errorf("provider response exceeds %d bytes", c.maxBody)
	}
	if err := json.Unmarshal(payload, output); err != nil {
		return fmt.Errorf("decode provider response: %w", err)
	}
	return nil
}
