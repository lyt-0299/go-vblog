package release

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const defaultWebhookBodyLimit int64 = 1 << 20

type WebhookConsumer interface {
	// Consume returns duplicate=true when deliveryID has already been committed.
	Consume(context.Context, string, string, []byte) (duplicate bool, err error)
}

type WebhookHandler struct {
	secret   []byte
	consumer WebhookConsumer
	maxBody  int64
}

func NewWebhookHandler(secret []byte, consumer WebhookConsumer) (*WebhookHandler, error) {
	if len(secret) < 16 || consumer == nil {
		return nil, errors.New("webhook secret of at least 16 bytes and consumer are required")
	}
	return &WebhookHandler{secret: append([]byte(nil), secret...), consumer: consumer, maxBody: defaultWebhookBodyLimit}, nil
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	deliveryID := strings.TrimSpace(r.Header.Get("X-Vblog-Delivery"))
	event := strings.TrimSpace(r.Header.Get("X-Vblog-Event"))
	if deliveryID == "" || event == "" {
		http.Error(w, "delivery and event headers are required", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBody))
	if err != nil {
		http.Error(w, "webhook body is too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}
	if !verifyWebhookSignature(h.secret, body, r.Header.Get("X-Vblog-Signature")) {
		http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
		return
	}
	duplicate, err := h.consumer.Consume(r.Context(), deliveryID, event, body)
	if err != nil {
		http.Error(w, "webhook processing failed", http.StatusInternalServerError)
		return
	}
	if duplicate {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func verifyWebhookSignature(secret, body []byte, header string) bool {
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	provided, err := hex.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(body)
	return hmac.Equal(provided, mac.Sum(nil))
}

func SignWebhook(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(body)
	return fmt.Sprintf("sha256=%x", mac.Sum(nil))
}
