package audit

import (
	"encoding/json"
	"strings"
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
		var output any
		if err := json.Unmarshal(sanitized, &output); err != nil {
			t.Fatal(err)
		}
		assertSensitiveValuesRedacted(t, output)
	})
}

func assertSensitiveValuesRedacted(t *testing.T, value any) {
	t.Helper()
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			if _, sensitive := sensitiveKeys[strings.ToLower(key)]; sensitive {
				if child != "***" {
					t.Fatalf("sensitive key %q was not redacted: %#v", key, child)
				}
				continue
			}
			assertSensitiveValuesRedacted(t, child)
		}
	case []any:
		for _, child := range item {
			assertSensitiveValuesRedacted(t, child)
		}
	}
}
