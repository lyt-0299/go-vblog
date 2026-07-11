package audit

import (
	"strings"
	"testing"
)

func TestSanitizeJSON(t *testing.T) {
	output := string(SanitizeJSON([]byte(`{"username":"ops","password":"plain","nested":{"token":"abc"}}`)))
	if strings.Contains(output, "plain") || strings.Contains(output, "abc") {
		t.Fatalf("secret leaked: %s", output)
	}
	if !strings.Contains(output, "ops") {
		t.Fatalf("normal field removed: %s", output)
	}
}
