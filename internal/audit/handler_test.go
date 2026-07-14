package audit

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

type captureReader struct {
	filter Filter
	items  []Event
}

func (r *captureReader) List(_ context.Context, filter Filter) ([]Event, int64, error) {
	r.filter = filter
	return r.items, int64(len(r.items)), nil
}

func TestHandlerRejectsInvalidActorInsteadOfRemovingFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reader := &captureReader{}
	handler := NewHandler(reader, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/?actor_id=not-a-number", nil)

	handler.List(c)
	if len(c.Errors) != 1 {
		t.Fatalf("errors=%v", c.Errors)
	}
	appErr, ok := apperror.From(c.Errors.Last().Err)
	if !ok || appErr.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("error=%v", c.Errors.Last().Err)
	}
}

func TestHandlerRejectsPageThatCouldProduceUnsafeOffset(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler(&captureReader{}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/?page=100001", nil)

	handler.List(c)
	if len(c.Errors) != 1 {
		t.Fatalf("errors=%v", c.Errors)
	}
}

func TestHandlerDefaultsToBoundedRangeAndWritesRawJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reader := &captureReader{items: []Event{{
		EventID: "event-1", Payload: json.RawMessage(`{"node_id":42}`), OccurredAt: time.Now().UTC(),
	}}}
	handler := NewHandler(reader, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	handler.List(c)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	window := reader.filter.End.Sub(reader.filter.Start)
	if window < 23*time.Hour || window > 25*time.Hour {
		t.Fatalf("default query window=%s", window)
	}
	if !strings.Contains(response.Body.String(), `"payload":{"node_id":42}`) {
		t.Fatalf("payload should be a JSON object: %s", response.Body.String())
	}
}

func TestParseRangeRejectsReverseAndUnboundedRanges(t *testing.T) {
	now := time.Now().UTC()
	if _, _, err := parseRange(now.Format(time.RFC3339), now.Add(-time.Hour).Format(time.RFC3339), now); err == nil {
		t.Fatal("expected reverse range error")
	}
	if _, _, err := parseRange(now.Add(-32*24*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339), now); err == nil {
		t.Fatal("expected overlong range error")
	}
}
