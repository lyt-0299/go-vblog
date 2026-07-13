package job

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type LogWriter interface {
	Write(context.Context, string, string) error
}
type Executor interface {
	Execute(context.Context, json.RawMessage, LogWriter) (json.RawMessage, error)
}

type Registry struct{ items map[string]Executor }

func NewRegistry() *Registry { return &Registry{items: map[string]Executor{}} }
func (r *Registry) Register(name string, executor Executor) error {
	if name == "" || executor == nil {
		return fmt.Errorf("invalid executor")
	}
	if _, ok := r.items[name]; ok {
		return fmt.Errorf("executor %s already registered", name)
	}
	r.items[name] = executor
	return nil
}
func (r *Registry) Get(name string) (Executor, bool) {
	executor, ok := r.items[name]
	return executor, ok
}

type HTTPProbeExecutor struct{ client *http.Client }

func NewHTTPProbeExecutor() *HTTPProbeExecutor {
	return &HTTPProbeExecutor{client: &http.Client{Timeout: 15 * time.Second}}
}
func (e *HTTPProbeExecutor) Execute(ctx context.Context, raw json.RawMessage, logs LogWriter) (json.RawMessage, error) {
	var params struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &params); err != nil || params.URL == "" {
		return nil, fmt.Errorf("url is required")
	}
	if err := validateProbeURL(params.URL); err != nil {
		return nil, err
	}
	_ = logs.Write(ctx, "info", "start HTTP probe")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, params.URL, nil)
	if err != nil {
		return nil, err
	}
	response, err := e.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	result, _ := json.Marshal(map[string]any{"status_code": response.StatusCode})
	if response.StatusCode >= 500 {
		return result, fmt.Errorf("probe returned %d", response.StatusCode)
	}
	return result, nil
}

func validateProbeURL(raw string) error {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" {
		return fmt.Errorf("invalid probe URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("probe URL scheme must be http or https")
	}
	hostname := strings.ToLower(parsed.Hostname())
	if hostname == "localhost" || strings.HasSuffix(hostname, ".localhost") {
		return fmt.Errorf("probe URL target is not allowed")
	}
	if address, parseErr := netip.ParseAddr(hostname); parseErr == nil {
		if address.IsLoopback() || address.IsPrivate() || address.IsLinkLocalUnicast() || address.IsUnspecified() {
			return fmt.Errorf("probe URL target is not allowed")
		}
	}
	return nil
}
