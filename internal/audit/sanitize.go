package audit

import (
	"encoding/json"
	"strings"
)

var sensitiveKeys = map[string]struct{}{
	"password": {}, "password_hash": {}, "token": {}, "access_token": {},
	"refresh_token": {}, "secret": {}, "api_key": {}, "kubeconfig": {},
}

func SanitizeJSON(input []byte) []byte {
	if len(input) == 0 {
		return []byte(`{}`)
	}
	var value any
	if err := json.Unmarshal(input, &value); err != nil {
		return []byte(`{"redacted":"invalid-json"}`)
	}
	sanitizeValue(value)
	output, err := json.Marshal(value)
	if err != nil {
		return []byte(`{"redacted":"encode-error"}`)
	}
	return output
}

func sanitizeValue(value any) {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			if _, ok := sensitiveKeys[strings.ToLower(key)]; ok {
				item[key] = "***"
				continue
			}
			sanitizeValue(child)
		}
	case []any:
		for _, child := range item {
			sanitizeValue(child)
		}
	}
}
