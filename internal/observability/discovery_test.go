package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"vblog-stage1-book-api/internal/cmdb"
)

func TestBuildHostTargetGroupsFiltersInactiveAssets(t *testing.T) {
	groups := BuildHostTargetGroups([]cmdb.Host{{ID: 1, Hostname: "web", PrivateIP: "10.0.0.1", Status: cmdb.HostStatusActive}, {ID: 2, Hostname: "old", PrivateIP: "10.0.0.2", Status: cmdb.HostStatusRetired}}, 9100)
	if len(groups) != 1 || groups[0].Targets[0] != "10.0.0.1:9100" {
		t.Fatalf("groups=%#v", groups)
	}
}
func TestInjectTraceContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), traceparentKey{}, "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	request := httptest.NewRequest(http.MethodGet, "http://service.local", nil)
	InjectTraceContext(ctx, request)
	if request.Header.Get(TraceparentHeader) == "" {
		t.Fatal("traceparent missing")
	}
}
