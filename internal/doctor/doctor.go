package doctor

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"vblog-stage1-book-api/internal/config"
)

const (
	SchemaVersion = "v1"
	StatusPassed  = "passed"
	StatusFailed  = "failed"
)

var ErrUnhealthy = errors.New("doctor found failed checks")

// Failure keeps the original cause for errors.Is/errors.As while exposing only
// a stable code and a safe message in the machine-readable report.
type Failure struct {
	Code    string
	Message string
	Cause   error
}

func (e *Failure) Error() string { return e.Message }
func (e *Failure) Unwrap() error { return e.Cause }

func fail(code, message string, cause error) error {
	return &Failure{Code: code, Message: message, Cause: cause}
}

type Result struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Required   bool   `json:"required"`
	DurationMS int64  `json:"duration_ms"`
	Code       string `json:"code,omitempty"`
	Message    string `json:"message,omitempty"`
}

type Report struct {
	SchemaVersion string   `json:"schema_version"`
	Status        string   `json:"status"`
	Checks        []Result `json:"checks"`
}

func (r Report) Healthy() bool {
	if len(r.Checks) == 0 || r.Status != StatusPassed {
		return false
	}
	for _, result := range r.Checks {
		if result.Required && result.Status != StatusPassed {
			return false
		}
	}
	return true
}

type Check interface {
	Name() string
	Run(context.Context) error
}

type Runner struct {
	checks          []Check
	perCheckTimeout time.Duration
}

func New(perCheckTimeout time.Duration, checks ...Check) *Runner {
	if perCheckTimeout <= 0 {
		perCheckTimeout = 3 * time.Second
	}
	return &Runner{checks: append([]Check(nil), checks...), perCheckTimeout: perCheckTimeout}
}

func (r *Runner) Run(ctx context.Context) Report {
	report := Report{SchemaVersion: SchemaVersion, Status: StatusPassed, Checks: make([]Result, 0, len(r.checks))}
	if len(r.checks) == 0 {
		report.Status = StatusFailed
		return report
	}
	for _, check := range r.checks {
		result := Result{Name: check.Name(), Status: StatusFailed, Required: true}
		if err := ctx.Err(); err != nil {
			result.Code, result.Message = contextFailure(err)
			report.Checks = append(report.Checks, result)
			report.Status = StatusFailed
			continue
		}

		started := time.Now()
		checkCtx, cancel := context.WithTimeout(ctx, r.perCheckTimeout)
		err := check.Run(checkCtx)
		cancel()
		result.DurationMS = time.Since(started).Milliseconds()
		if err == nil {
			result.Status = StatusPassed
			result.Message = "check passed"
		} else {
			result.Code, result.Message = safeFailure(err)
			report.Status = StatusFailed
		}
		report.Checks = append(report.Checks, result)
	}
	return report
}

func contextFailure(err error) (string, string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return "TIMEOUT", "check did not finish before the deadline"
	}
	return "CONTEXT_CANCELED", "check was canceled before it started"
}

func safeFailure(err error) (string, string) {
	var failure *Failure
	if errors.As(err, &failure) {
		return failure.Code, failure.Message
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "TIMEOUT", "check did not finish before the deadline"
	}
	if errors.Is(err, context.Canceled) {
		return "CONTEXT_CANCELED", "check was canceled"
	}
	return "CHECK_FAILED", "check failed; inspect service logs for the underlying cause"
}

func WriteJSON(w io.Writer, report Report) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

type ConfigCheck struct{ Config config.Config }

func (ConfigCheck) Name() string { return "configuration" }
func (c ConfigCheck) Run(context.Context) error {
	if err := c.Config.Validate(); err != nil {
		return fail("INVALID_CONFIGURATION", "configuration is invalid", err)
	}
	return nil
}

type Database interface {
	PingContext(context.Context) error
	Close() error
}

type DatabaseOpener func(config.DatabaseConfig) (Database, error)

type DatabaseCheck struct {
	Config config.DatabaseConfig
	Open   DatabaseOpener
}

func (DatabaseCheck) Name() string { return "database" }
func (c DatabaseCheck) Run(ctx context.Context) error {
	opener := c.Open
	if opener == nil {
		opener = func(cfg config.DatabaseConfig) (Database, error) {
			return sql.Open(cfg.Driver, cfg.DSN)
		}
	}
	db, err := opener(c.Config)
	if err != nil {
		return fail("DATABASE_UNAVAILABLE", "database handle could not be created", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fail("DATABASE_UNAVAILABLE", "database did not answer before the deadline", err)
	}
	return nil
}

type HTTPCheck struct {
	URL    string
	Client *http.Client
}

func (HTTPCheck) Name() string { return "http_ready" }
func (c HTTPCheck) Run(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return fail("INVALID_URL", "readiness URL is invalid", err)
	}
	if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
		return fail("INVALID_URL", "readiness URL must use http or https", nil)
	}
	if request.URL.Host == "" || request.URL.User != nil {
		return fail("INVALID_URL", "readiness URL must be absolute and must not contain credentials", nil)
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fail("TIMEOUT", "readiness request exceeded its deadline", err)
		}
		return fail("NETWORK_UNAVAILABLE", "readiness endpoint could not be reached", err)
	}
	defer response.Body.Close()
	const responseLimit = 32 << 10
	body, err := io.ReadAll(io.LimitReader(response.Body, responseLimit+1))
	if err != nil {
		return fail("READ_RESPONSE", "readiness response could not be read", err)
	}
	if len(body) > responseLimit {
		return fail("RESPONSE_TOO_LARGE", "readiness response exceeded 32 KiB", nil)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fail("UNEXPECTED_STATUS", fmt.Sprintf("readiness endpoint returned HTTP %d", response.StatusCode), nil)
	}
	return nil
}
