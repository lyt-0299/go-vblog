package observability

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type fakeQueryClient struct {
	errors map[string]error
}

func (f fakeQueryClient) Query(
	_ context.Context,
	name string,
	_ time.Time,
) (PrometheusQueryResult, error) {
	if err := f.errors[name]; err != nil {
		return PrometheusQueryResult{}, err
	}
	data := json.RawMessage(`{"resultType":"vector","result":[{"metric":{},"value":[1,"0.5"]}]}`)
	return PrometheusQueryResult{Name: name, Data: data}, nil
}

func TestOverviewKeepsSuccessfulPanelsWhenSomeQueriesFail(t *testing.T) {
	service := NewService(
		fakeQueryClient{errors: map[string]error{
			"pipeline_http_error_ratio": context.DeadlineExceeded,
			"pipeline_http_p95_seconds": errors.New("connection refused"),
		}},
		time.Second,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	overview := service.Overview(context.Background())
	if !overview.Partial || len(overview.Panels) != len(overviewQueryNames) {
		t.Fatalf("overview=%+v", overview)
	}
	if got := overview.Panels["pipeline_http_error_ratio"]; got.Error != "timeout" {
		t.Fatalf("timeout panel=%+v", got)
	}
	if got := overview.Panels["vblog_release_pending"]; got.Status != "ready" {
		t.Fatalf("successful panel=%+v", got)
	}
}

func TestOverviewMarksEmptyVector(t *testing.T) {
	service := NewService(
		queryClientFunc(func(_ context.Context, name string, _ time.Time) (PrometheusQueryResult, error) {
			return PrometheusQueryResult{
				Name: name,
				Data: json.RawMessage(`{"resultType":"vector","result":[]}`),
			}, nil
		}),
		time.Second,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	overview := service.Overview(context.Background())
	for name, panel := range overview.Panels {
		if panel.Status != "empty" {
			t.Fatalf("%s panel=%+v", name, panel)
		}
	}
}

func TestOverviewAppliesPerQueryTimeout(t *testing.T) {
	service := NewService(
		queryClientFunc(func(ctx context.Context, name string, _ time.Time) (PrometheusQueryResult, error) {
			<-ctx.Done()
			return PrometheusQueryResult{Name: name}, ctx.Err()
		}),
		10*time.Millisecond,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	overview := service.Overview(context.Background())
	if overview.Partial {
		t.Fatal("all failed is unavailable, not partial")
	}
	for name, panel := range overview.Panels {
		if panel.Status != "error" || panel.Error != "timeout" {
			t.Fatalf("%s panel=%+v", name, panel)
		}
	}
}

type queryClientFunc func(
	context.Context,
	string,
	time.Time,
) (PrometheusQueryResult, error)

func (f queryClientFunc) Query(
	ctx context.Context,
	name string,
	at time.Time,
) (PrometheusQueryResult, error) {
	return f(ctx, name, at)
}
