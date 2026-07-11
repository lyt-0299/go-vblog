package release

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeWebhookConsumer struct{ seen map[string]struct{} }

func (f *fakeWebhookConsumer) Consume(_ context.Context, deliveryID, _ string, _ []byte) (bool, error) {
	if _, ok := f.seen[deliveryID]; ok {
		return true, nil
	}
	f.seen[deliveryID] = struct{}{}
	return false, nil
}

func TestWebhookHandlerVerifiesSignatureAndDeduplicates(t *testing.T) {
	secret := []byte("stage15-webhook-secret")
	handler, _ := NewWebhookHandler(secret, &fakeWebhookConsumer{seen: map[string]struct{}{}})
	body := []byte(`{"status":"success"}`)

	call := func() int {
		request := httptest.NewRequest(http.MethodPost, "/webhooks/release", strings.NewReader(string(body)))
		request.Header.Set("X-Vblog-Delivery", "delivery-7")
		request.Header.Set("X-Vblog-Event", "pipeline")
		request.Header.Set("X-Vblog-Signature", SignWebhook(secret, body))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	if first, second := call(), call(); first != http.StatusAccepted || second != http.StatusOK {
		t.Fatalf("first=%d second=%d", first, second)
	}
}

func TestWebhookHandlerRejectsInvalidSignature(t *testing.T) {
	handler, _ := NewWebhookHandler([]byte("stage15-webhook-secret"), &fakeWebhookConsumer{seen: map[string]struct{}{}})
	request := httptest.NewRequest(http.MethodPost, "/webhooks/release", strings.NewReader(`{}`))
	request.Header.Set("X-Vblog-Delivery", "delivery-8")
	request.Header.Set("X-Vblog-Event", "pipeline")
	request.Header.Set("X-Vblog-Signature", "sha256=00")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", response.Code)
	}
}
