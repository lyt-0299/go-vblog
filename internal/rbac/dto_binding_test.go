package rbac

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSliceBindingDistinguishesNilFromEmpty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name    string
		body    string
		target  func() any
		wantErr bool
	}{
		{name: "missing permission_ids", body: `{}`, target: func() any { return &ReplaceRolePermissionsRequest{} }, wantErr: true},
		{name: "null permission_ids", body: `{"permission_ids":null}`, target: func() any { return &ReplaceRolePermissionsRequest{} }, wantErr: true},
		{name: "empty permission_ids", body: `{"permission_ids":[]}`, target: func() any { return &ReplaceRolePermissionsRequest{} }},
		{name: "missing role_ids", body: `{}`, target: func() any { return &ReplaceUserRolesRequest{} }, wantErr: true},
		{name: "empty role_ids", body: `{"role_ids":[]}`, target: func() any { return &ReplaceUserRolesRequest{} }},
		{name: "missing scope values", body: `{"resource":"environment"}`, target: func() any { return &ReplaceRoleScopesRequest{} }, wantErr: true},
		{name: "empty scope values passes binding", body: `{"resource":"environment","values":[]}`, target: func() any { return &ReplaceRoleScopesRequest{} }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			context, _ := gin.CreateTestContext(httptest.NewRecorder())
			context.Request = httptest.NewRequest("PUT", "/", strings.NewReader(tt.body))
			context.Request.Header.Set("Content-Type", "application/json")
			err := context.ShouldBindJSON(tt.target())
			if (err != nil) != tt.wantErr {
				t.Fatalf("binding error=%v wantErr=%v", err, tt.wantErr)
			}
		})
	}
}

func TestBindingRejectsOversizedIDBatch(t *testing.T) {
	values := make([]uint, maxBindingIDs+1)
	for index := range values {
		values[index] = uint(index + 1)
	}
	body, err := json.Marshal(map[string]any{"permission_ids": values})
	if err != nil {
		t.Fatal(err)
	}

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("PUT", "/", strings.NewReader(string(body)))
	context.Request.Header.Set("Content-Type", "application/json")
	if err := context.ShouldBindJSON(&ReplaceRolePermissionsRequest{}); err == nil {
		t.Fatal("expected more than 100 permission IDs to fail binding")
	}
}
