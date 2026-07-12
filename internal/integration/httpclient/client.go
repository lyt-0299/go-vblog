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
	// httpClient 是进程内复用的 *http.Client；Timeout 为所有出站请求设置总上限。
	httpClient *http.Client
	// baseURL 是构造阶段校验后的 *url.URL，后续请求只追加受控 path。
	baseURL *url.URL
	maxBody int64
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
	// endpoint 是 *url.URL；JoinPath 会按 URL 规则拼接相对路径。
	endpoint := c.baseURL.JoinPath(path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return fmt.Errorf("build provider request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	// resp 是 *http.Response；ctx 取消和 Client.Timeout 都会中断 Do。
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

	// payload 是 []byte；多读 1 字节用于判断响应是否超过 maxBody。
	payload, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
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
