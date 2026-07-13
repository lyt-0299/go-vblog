package observability

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"crypto/sha256"
)

const maxAlertsPerDelivery = 200

type AlertmanagerPayload struct {
	Status   string              `json:"status"`
	Receiver string              `json:"receiver"`
	Alerts   []AlertmanagerAlert `json:"alerts"`
}

type AlertmanagerAlert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    time.Time         `json:"startsAt"`
	EndsAt      time.Time         `json:"endsAt"`
	Fingerprint string            `json:"fingerprint"`
}

type AlertEvent struct {
	Fingerprint string
	Status      string
	Receiver    string
	Labels      map[string]string
	Annotations map[string]string
	StartsAt    time.Time
	EndsAt      time.Time
}

type AlertSink interface {
	UpsertAlert(context.Context, AlertEvent) (duplicate bool, err error)
}

type AlertmanagerHandler struct {
	token   string
	sink    AlertSink
	maxBody int64
}

func NewAlertmanagerHandler(token string, sink AlertSink) (*AlertmanagerHandler, error) {
	if len(token) < 16 || sink == nil {
		return nil, errors.New("alertmanager bearer token of at least 16 bytes and sink are required")
	}
	return &AlertmanagerHandler{token: token, sink: sink, maxBody: 1 << 20}, nil
}

func (h *AlertmanagerHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	authorization := r.Header.Get("Authorization")
	if !strings.HasPrefix(authorization, "Bearer ") {
		http.Error(w, "invalid alertmanager token", http.StatusUnauthorized)
		return
	}
	provided := strings.TrimPrefix(authorization, "Bearer ")
	if subtle.ConstantTimeCompare([]byte(provided), []byte(h.token)) != 1 {
		http.Error(w, "invalid alertmanager token", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBody))
	if err != nil {
		http.Error(w, "alertmanager body is too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}
	var payload AlertmanagerPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "invalid alertmanager payload", http.StatusBadRequest)
		return
	}
	if len(payload.Alerts) > maxAlertsPerDelivery {
		http.Error(w, "too many alerts in one delivery", http.StatusBadRequest)
		return
	}
	events := make([]AlertEvent, 0, len(payload.Alerts))
	for _, alert := range payload.Alerts {
		if alert.Status != "firing" && alert.Status != "resolved" {
			http.Error(w, "invalid alert status", http.StatusBadRequest)
			return
		}
		fingerprint := alert.Fingerprint
		if fingerprint == "" {
			fingerprint = stableAlertFingerprint(alert.Labels, alert.StartsAt)
		}
		if len(fingerprint) > 128 {
			http.Error(w, "invalid alert fingerprint", http.StatusBadRequest)
			return
		}
		events = append(events, AlertEvent{Fingerprint: fingerprint, Status: alert.Status,
			Receiver: payload.Receiver, Labels: alert.Labels, Annotations: alert.Annotations,
			StartsAt: alert.StartsAt, EndsAt: alert.EndsAt})
	}
	// 先完成整批格式校验，再开始写 Sink，避免后面的坏数据造成半批消费。
	for _, event := range events {
		_, err := h.sink.UpsertAlert(r.Context(), event)
		if err != nil {
			http.Error(w, "persist alertmanager event failed", http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

func stableAlertFingerprint(labels map[string]string, startsAt time.Time) string {
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	hash := sha256.New()
	for _, key := range keys {
		_, _ = fmt.Fprintf(hash, "%s=%s\x00", key, labels[key])
	}
	_, _ = fmt.Fprintf(hash, "%s", startsAt.UTC().Format(time.RFC3339Nano))
	return fmt.Sprintf("%x", hash.Sum(nil))
}
