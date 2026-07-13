package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeAlertSink struct{ events []AlertEvent }

func (f *fakeAlertSink) UpsertAlert(_ context.Context, event AlertEvent) (bool, error) {
	f.events = append(f.events, event)
	return false, nil
}

func TestAlertmanagerHandlerAuthenticatesAndNormalizes(t *testing.T) {
	sink := &fakeAlertSink{}
	handler, _ := NewAlertmanagerHandler("stage16-alert-token", sink)
	body := `{"receiver":"ops","alerts":[{"status":"firing","labels":{"alertname":"HighError","service":"vblog"},"startsAt":"2026-07-12T00:00:00Z"}]}`
	request := httptest.NewRequest(http.MethodPost, "/webhooks/alertmanager", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer stage16-alert-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || len(sink.events) != 1 || sink.events[0].Fingerprint == "" {
		t.Fatalf("status=%d events=%+v", response.Code, sink.events)
	}
}

func TestAlertmanagerHandlerRejectsInvalidToken(t *testing.T) {
	handler, _ := NewAlertmanagerHandler("stage16-alert-token", &fakeAlertSink{})
	request := httptest.NewRequest(http.MethodPost, "/webhooks/alertmanager", strings.NewReader(`{}`))
	request.Header.Set("Authorization", "Bearer wrong")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", response.Code)
	}
}

func TestAlertmanagerHandlerRequiresBearerScheme(t *testing.T) {
	handler, _ := NewAlertmanagerHandler("stage16-alert-token", &fakeAlertSink{})
	request := httptest.NewRequest(http.MethodPost, "/webhooks/alertmanager", strings.NewReader(`{"alerts":[]}`))
	request.Header.Set("Authorization", "stage16-alert-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", response.Code)
	}
}

func TestAlertmanagerHandlerValidatesWholeBatchBeforePersisting(t *testing.T) {
	sink := &fakeAlertSink{}
	handler, _ := NewAlertmanagerHandler("stage16-alert-token", sink)
	body := `{"alerts":[{"status":"firing","labels":{"alertname":"HighError"}},{"status":"unknown","labels":{"alertname":"Broken"}}]}`
	request := httptest.NewRequest(http.MethodPost, "/webhooks/alertmanager", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer stage16-alert-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || len(sink.events) != 0 {
		t.Fatalf("status=%d events=%+v", response.Code, sink.events)
	}
}
