package doctor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"vblog-stage1-book-api/internal/config"
)

type Result struct {
	Name     string        `json:"name"`
	OK       bool          `json:"ok"`
	Duration time.Duration `json:"duration"`
	Message  string        `json:"message,omitempty"`
}

type Check interface {
	Name() string
	Run(context.Context) error
}

type Runner struct{ checks []Check }

func New(checks ...Check) *Runner { return &Runner{checks: checks} }

func (r *Runner) Run(ctx context.Context) []Result {
	results := make([]Result, 0, len(r.checks))
	for _, check := range r.checks {
		if err := ctx.Err(); err != nil {
			results = append(results, Result{Name: check.Name(), Message: "check not started: " + err.Error()})
			continue
		}
		started := time.Now()
		err := check.Run(ctx)
		result := Result{Name: check.Name(), OK: err == nil, Duration: time.Since(started)}
		if err != nil {
			result.Message = err.Error()
		}
		results = append(results, result)
	}
	return results
}

func AllOK(results []Result) bool {
	for _, result := range results {
		if !result.OK {
			return false
		}
	}
	return true
}

func WriteJSON(w io.Writer, results []Result) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(results)
}

type ConfigCheck struct{ Path string }

func (c ConfigCheck) Name() string { return "config" }
func (c ConfigCheck) Run(context.Context) error {
	_, err := config.Load(c.Path)
	return err
}

type HTTPCheck struct {
	URL     string
	Client  *http.Client
	Timeout time.Duration
}

func (c HTTPCheck) Name() string { return "http_ready" }
func (c HTTPCheck) Run(ctx context.Context) error {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := c.Client
	if client == nil {
		client = &http.Client{}
	}
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, c.URL, nil)
	if err != nil {
		return fmt.Errorf("create readiness request: %w", err)
	}
	if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
		return fmt.Errorf("readiness URL must use http or https")
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("request readiness: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 32<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("readiness returned HTTP %d", response.StatusCode)
	}
	return nil
}
