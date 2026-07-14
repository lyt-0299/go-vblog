package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type StartReleaseRunInput struct {
	ExternalKey string `json:"external_key"`
	Environment string `json:"environment"`
	Namespace   string `json:"namespace"`
	Deployment  string `json:"deployment"`
	Container   string `json:"container"`
	Image       string `json:"image"`
}

type RunStep struct {
	ID         uint       `json:"id"`
	Position   int        `json:"position"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Result     string     `json:"result,omitempty"`
	ErrorCode  string     `json:"error_code,omitempty"`
	Error      string     `json:"error,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// Run 是 go-pipeline 的 HTTP DTO；它不是 Vblog 的 GORM Model。
type Run struct {
	ID                uint       `json:"id"`
	DefinitionID      uint       `json:"definition_id"`
	DefinitionVersion int        `json:"definition_version"`
	ExternalKey       string     `json:"external_key,omitempty"`
	Environment       string     `json:"environment"`
	Status            string     `json:"status"`
	CurrentStep       int        `json:"current_step"`
	TotalSteps        int        `json:"total_steps"`
	RequestID         string     `json:"request_id"`
	ErrorCode         string     `json:"error_code,omitempty"`
	Error             string     `json:"error,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
	Steps             []RunStep  `json:"steps"`
}

type RunClient interface {
	StartReleaseRun(context.Context, Identity, StartReleaseRunInput) (Run, error)
	GetPipelineRun(context.Context, Identity, uint) (Run, error)
}

func (c *Client) StartReleaseRun(
	ctx context.Context,
	identity Identity,
	input StartReleaseRunInput,
) (Run, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return Run{}, fmt.Errorf("encode release run: %w", err)
	}
	var output Run
	endpoint := c.baseURL.JoinPath("api", "v1", "release-runs")
	if err := c.do(ctx, identity, http.MethodPost, endpoint, bytes.NewReader(payload), &output); err != nil {
		return Run{}, err
	}
	if output.ID == 0 || output.ExternalKey != input.ExternalKey || output.Environment != input.Environment {
		return Run{}, fmt.Errorf("%w: release run response does not match request", ErrBadResponse)
	}
	if output.Steps == nil {
		output.Steps = []RunStep{}
	}
	return output, nil
}

func (c *Client) GetPipelineRun(ctx context.Context, identity Identity, id uint) (Run, error) {
	if id == 0 {
		return Run{}, fmt.Errorf("pipeline run id is required")
	}
	endpoint := c.baseURL.JoinPath("api", "v1", "pipeline-runs", strconv.FormatUint(uint64(id), 10))
	var output Run
	if err := c.do(ctx, identity, http.MethodGet, endpoint, nil, &output); err != nil {
		return Run{}, err
	}
	if output.ID != id {
		return Run{}, fmt.Errorf("%w: pipeline run response id mismatch", ErrBadResponse)
	}
	if output.Steps == nil {
		output.Steps = []RunStep{}
	}
	return output, nil
}

var _ RunClient = (*Client)(nil)
