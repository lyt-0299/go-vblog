package audit

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const MaxPayloadBytes = 16 << 10

var sensitiveKeys = map[string]struct{}{
	"password": {}, "password_hash": {}, "token": {}, "access_token": {},
	"refresh_token": {}, "secret": {}, "api_key": {}, "kubeconfig": {},
	"authorization": {}, "cookie": {}, "client_secret": {}, "private_key": {},
}

func truncateUTF8(value string, maxBytes int) string {
	for len(value) > maxBytes {
		_, size := utf8.DecodeLastRuneInString(value)
		if size == 0 {
			return ""
		}
		value = value[:len(value)-size]
	}
	return value
}

func SanitizeJSON(input []byte) json.RawMessage {
	if len(input) == 0 {
		return json.RawMessage(`{}`)
	}
	if len(input) > MaxPayloadBytes {
		return json.RawMessage(`{"redacted":"payload-too-large"}`)
	}
	var value any
	if err := json.Unmarshal(input, &value); err != nil {
		return json.RawMessage(`{"redacted":"invalid-json"}`)
	}
	sanitizeValue(value)
	output, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{"redacted":"encode-error"}`)
	}
	// HTML 转义等编码行为可能让输出大于输入；持久化边界必须同时限制最终结果。
	if len(output) > MaxPayloadBytes {
		return json.RawMessage(`{"redacted":"payload-too-large"}`)
	}
	// Marshal 返回一块新切片；异步 worker 不再与调用者共享 input 的底层数组。
	return json.RawMessage(output)
}

func sanitizeValue(value any) {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			if _, ok := sensitiveKeys[strings.ToLower(strings.TrimSpace(key))]; ok {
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
