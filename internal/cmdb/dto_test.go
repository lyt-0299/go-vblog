package cmdb

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestGormModelsDoNotDefineHTTPJSONContract(t *testing.T) {
	for _, model := range []any{Host{}, AssetChange{}, SyncRun{}, Credential{}} {
		modelType := reflect.TypeOf(model)
		for index := 0; index < modelType.NumField(); index++ {
			field := modelType.Field(index)
			if tag := field.Tag.Get("json"); tag != "" && tag != "-" {
				t.Fatalf("%s.%s unexpectedly defines json tag %q", modelType.Name(), field.Name, tag)
			}
		}
	}
	credentialType := reflect.TypeOf(Credential{})
	for _, fieldName := range []string{"Ciphertext", "Nonce"} {
		field, _ := credentialType.FieldByName(fieldName)
		if field.Tag.Get("json") != "-" {
			t.Fatalf("Credential.%s must remain excluded from accidental JSON encoding", fieldName)
		}
	}
	payload, err := json.Marshal(Credential{Ciphertext: []byte("cipher-secret"), Nonce: []byte("nonce-secret")})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "cipher-secret") || strings.Contains(string(payload), "nonce-secret") || strings.Contains(string(payload), "Ciphertext") || strings.Contains(string(payload), "Nonce") {
		t.Fatalf("credential secret fields leaked to JSON: %s", payload)
	}
}

func TestHostResponseKeepsExistingSnakeCaseContract(t *testing.T) {
	payload, err := json.Marshal(Host{ID: 7, Hostname: "api-prod-01", PrivateIP: "10.0.0.1"}.ToResponse())
	if err != nil {
		t.Fatal(err)
	}
	jsonText := string(payload)
	for _, field := range []string{`"id":7`, `"hostname":"api-prod-01"`, `"private_ip":"10.0.0.1"`, `"external_id"`} {
		if !strings.Contains(jsonText, field) {
			t.Fatalf("response %s does not contain %s", jsonText, field)
		}
	}
	if strings.Contains(jsonText, `"last_seen_at"`) {
		t.Fatalf("nil last_seen_at must keep omitempty behavior: %s", jsonText)
	}
}
