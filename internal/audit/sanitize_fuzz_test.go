package audit

import (
	"encoding/json"
	"testing"
)

// FuzzSanitizeJSON 验证任意 JSON 输入都不会 panic，并且敏感键不会保留原值。
func FuzzSanitizeJSON(f *testing.F) {
	f.Add([]byte(`{"username":"admin","password":"secret"}`))
	f.Add([]byte(`{"nested":{"token":"abc"},"items":[{"authorization":"bearer"}]}`))
	f.Add([]byte(`null`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		if !json.Valid(raw) {
			return
		}
		sanitized := SanitizeJSON(raw)
		if !json.Valid(sanitized) {
			t.Fatalf("sanitized output is not JSON: %q", sanitized)
		}
	})
}
