package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxResponseBytes int64 = 1 << 20

var (
	ErrUnavailable = errors.New("pipeline unavailable")
	ErrTimeout     = errors.New("pipeline timeout")
	ErrBadResponse = errors.New("invalid pipeline response")
)

type RemoteError struct {
	Status    int
	Code      string
	Message   string
	RequestID string
}

func (e *RemoteError) Error() string {
	return fmt.Sprintf("pipeline returned %d %s", e.Status, e.Code)
}

type Client struct {
	baseURL *url.URL
	http    *http.Client
	maxBody int64
}

var _ JobClient = (*Client)(nil)

func NewClient(rawURL string, timeout time.Duration) (*Client, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("pipeline timeout must be positive")
	}
	return newClient(rawURL, &http.Client{
		Timeout: timeout,
		// 内部 API 不需要重定向；禁止把可信身份 Header 带到另一个 Host。
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
}

func newClient(rawURL string, httpClient *http.Client) (*Client, error) {
	baseURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" {
		return nil, fmt.Errorf("invalid pipeline base URL")
	}
	if baseURL.User != nil {
		return nil, fmt.Errorf("pipeline base URL must not contain credentials")
	}
	if httpClient == nil {
		return nil, fmt.Errorf("pipeline HTTP client is required")
	}
	return &Client{baseURL: baseURL, http: httpClient, maxBody: maxResponseBytes}, nil
}

func (c *Client) SubmitJob(ctx context.Context, identity Identity, input SubmitJobInput) (Job, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return Job{}, fmt.Errorf("encode submit job: %w", err)
	}
	var output Job
	if err := c.do(ctx, identity, http.MethodPost, c.jobsURL(), bytes.NewReader(payload), &output); err != nil {
		return Job{}, err
	}
	return output, nil
}

func (c *Client) GetJob(ctx context.Context, identity Identity, id uint) (Job, error) {
	if id == 0 {
		return Job{}, fmt.Errorf("job id is required")
	}
	endpoint := c.baseURL.JoinPath("api", "v1", "jobs", strconv.FormatUint(uint64(id), 10))
	var output Job
	if err := c.do(ctx, identity, http.MethodGet, endpoint, nil, &output); err != nil {
		return Job{}, err
	}
	return output, nil
}

func (c *Client) ListJobs(ctx context.Context, identity Identity, query ListJobsQuery) (JobPage, error) {
	endpoint := c.jobsURL()
	values := endpoint.Query()
	if status := strings.TrimSpace(query.Status); status != "" {
		values.Set("status", status)
	}
	values.Set("page", strconv.Itoa(query.Page))
	values.Set("page_size", strconv.Itoa(query.PageSize))
	endpoint.RawQuery = values.Encode()
	var output JobPage
	if err := c.do(ctx, identity, http.MethodGet, endpoint, nil, &output); err != nil {
		return JobPage{}, err
	}
	if output.Items == nil {
		output.Items = []Job{}
	}
	return output, nil
}

func (c *Client) jobsURL() *url.URL {
	return c.baseURL.JoinPath("api", "v1", "jobs")
}

func (c *Client) do(
	ctx context.Context,
	identity Identity,
	method string,
	endpoint *url.URL,
	body io.Reader,
	output any,
) error {
	requestID := strings.TrimSpace(identity.RequestID)
	if identity.UserID == 0 || requestID == "" || len(requestID) > 64 {
		return fmt.Errorf("pipeline identity requires user id and a 1-64 byte request id")
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return fmt.Errorf("build pipeline request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-User-ID", strconv.FormatUint(uint64(identity.UserID), 10))
	req.Header.Set("X-Request-ID", requestID)

	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("call pipeline: %w", ctxErr)
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return fmt.Errorf("%w: %v", ErrTimeout, err)
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	if err != nil {
		// Do 已返回响应头不代表请求已经完成；Client.Timeout 或调用方取消也可能
		// 发生在读取响应体期间，必须保留 timeout/cancellation 语义。
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("read pipeline response: %w", ctxErr)
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return fmt.Errorf("%w: read body: %v", ErrTimeout, err)
		}
		return fmt.Errorf("%w: read body: %v", ErrBadResponse, err)
	}
	if int64(len(payload)) > c.maxBody {
		return fmt.Errorf("%w: body exceeds %d bytes", ErrBadResponse, c.maxBody)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return decodeRemoteError(resp.StatusCode, payload, resp.Header.Get("X-Request-ID"))
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil || len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return fmt.Errorf("%w: decode success envelope", ErrBadResponse)
	}
	if err := json.Unmarshal(envelope.Data, output); err != nil {
		return fmt.Errorf("%w: decode data: %v", ErrBadResponse, err)
	}
	return nil
}

func decodeRemoteError(status int, payload []byte, headerRequestID string) error {
	var envelope struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil || envelope.Error.Code == "" {
		return fmt.Errorf("%w: decode error envelope for status %d", ErrBadResponse, status)
	}
	requestID := strings.TrimSpace(envelope.Error.RequestID)
	if requestID == "" {
		requestID = strings.TrimSpace(headerRequestID)
	}
	return &RemoteError{
		Status: status, Code: envelope.Error.Code,
		Message: envelope.Error.Message, RequestID: requestID,
	}
}

func (c *Client) CloseIdleConnections() {
	c.http.CloseIdleConnections()
}

// Destroy 接入 App 的反向销毁顺序，停止复用空闲下游连接。
func (c *Client) Destroy(context.Context) error {
	c.CloseIdleConnections()
	return nil
}
