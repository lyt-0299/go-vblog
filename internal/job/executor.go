package job

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
