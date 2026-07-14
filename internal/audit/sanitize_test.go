package audit

import (
	"strings"
	"testing"
)

func TestSanitizeJSON(t *testing.T) {
	output := string(SanitizeJSON([]byte(`{"username":"ops","password":"plain","nested":{"token":"abc"},"items":[{"Authorization":"bearer"}]}`)))
	if strings.Contains(output, "plain") || strings.Contains(output, "abc") || strings.Contains(output, "bearer") {
		t.Fatalf("secret leaked: %s", output)
	}
	if !strings.Contains(output, "ops") {
		t.Fatalf("normal field removed: %s", output)
	}
}

func TestSanitizeJSONLimitsPayload(t *testing.T) {
	output := string(SanitizeJSON([]byte(strings.Repeat("x", MaxPayloadBytes+1))))
	if !strings.Contains(output, "payload-too-large") {
		t.Fatalf("output=%s", output)
	}
}

func TestRecorderTakesPayloadOwnershipBeforeAsyncBoundary(t *testing.T) {
	recorder := NewRecorder(newRecorderRepository(), discardLogger(), 1)
	payload := []byte(`{"password":"plain","name":"node-a"}`)
	if !recorder.Emit(Event{EventID: "event-1", Payload: payload}) {
		t.Fatal("expected event to enter queue")
	}
	for index := range payload {
		payload[index] = 'x'
	}
	queued := <-recorder.queue
	if strings.Contains(string(queued.Payload), "plain") || !strings.Contains(string(queued.Payload), "node-a") {
		t.Fatalf("queued payload=%s", queued.Payload)
	}
}
