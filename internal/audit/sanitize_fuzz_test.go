package audit

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// This list intentionally does not reuse the production sensitiveKeys map.
// A production-key regression must not silently weaken the test oracle too.
var expectedSensitiveKeys = map[string]struct{}{
	"password": {}, "password_hash": {}, "token": {}, "access_token": {},
	"refresh_token": {}, "secret": {}, "api_key": {}, "kubeconfig": {},
	"authorization": {}, "cookie": {}, "client_secret": {}, "private_key": {},
}

func FuzzSanitizeJSON(f *testing.F) {
	f.Add([]byte(`{"password":"secret","name":"api"}`))
	f.Add([]byte(`{"nested":{" Authorization ":"bearer"}}`))
	f.Add([]byte(`not-json`))
	f.Add([]byte(`null`))
	// encoding/json escapes '<' by default, so this seed verifies the output bound too.
	f.Add([]byte(`{"note":"` + strings.Repeat("<", 3_000) + `"}`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		before := bytes.Clone(raw)
		first := SanitizeJSON(raw)
		second := SanitizeJSON(raw)

		if !bytes.Equal(raw, before) {
			t.Fatal("SanitizeJSON mutated caller-owned input")
		}
		if !json.Valid(first) {
			t.Fatalf("invalid JSON output: %q", first)
		}
		if len(first) > MaxPayloadBytes {
			t.Fatalf("output length=%d exceeds %d", len(first), MaxPayloadBytes)
		}
		if !bytes.Equal(first, second) {
			t.Fatalf("non-deterministic output: first=%q second=%q", first, second)
		}
		if again := SanitizeJSON(first); !bytes.Equal(first, again) {
			t.Fatalf("sanitization is not idempotent: first=%q again=%q", first, again)
		}

		var got any
		if err := json.Unmarshal(first, &got); err != nil {
			t.Fatal(err)
		}
		want := referenceSanitize(raw)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("SanitizeJSON(%q)=%#v want=%#v", raw, got, want)
		}
	})
}

func referenceSanitize(raw []byte) any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	if len(raw) > MaxPayloadBytes {
		return map[string]any{"redacted": "payload-too-large"}
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return map[string]any{"redacted": "invalid-json"}
	}
	referenceRedact(value)
	encoded, err := json.Marshal(value)
	if err != nil {
		return map[string]any{"redacted": "encode-error"}
	}
	if len(encoded) > MaxPayloadBytes {
		return map[string]any{"redacted": "payload-too-large"}
	}
	return value
}

func referenceRedact(value any) {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			if _, sensitive := expectedSensitiveKeys[strings.ToLower(strings.TrimSpace(key))]; sensitive {
				item[key] = "***"
				continue
			}
			referenceRedact(child)
		}
	case []any:
		for _, child := range item {
			referenceRedact(child)
		}
	}
}

var benchmarkSanitized json.RawMessage

func BenchmarkSanitizeJSON(b *testing.B) {
	payload := []byte(`{"request_id":"req-stage17","headers":{"Authorization":"Bearer secret"},"body":{"password":"hidden","note":"` + strings.Repeat("x", 4_096) + `"},"labels":["release","prod"]}`)
	b.ReportAllocs()
	for b.Loop() {
		benchmarkSanitized = SanitizeJSON(payload)
	}
}
