package kube

import "testing"

func TestRoutePolicyValidate(t *testing.T) {
	policy := RoutePolicy{AllowedHostSuffix: ".ops.example.com"}
	tests := []struct {
		name    string
		request RouteRequest
		wantErr bool
	}{
		{name: "allowed", request: RouteRequest{Host: "vblog.ops.example.com", PathPrefix: "/api", ServiceName: "vblog", ServicePort: 8081, TLSSecret: "ops-wildcard"}},
		{name: "foreign host", request: RouteRequest{Host: "attacker.example.net", PathPrefix: "/", ServiceName: "vblog", ServicePort: 8081, TLSSecret: "ops-wildcard"}, wantErr: true},
		{name: "path traversal", request: RouteRequest{Host: "vblog.ops.example.com", PathPrefix: "/../admin", ServiceName: "vblog", ServicePort: 8081, TLSSecret: "ops-wildcard"}, wantErr: true},
		{name: "missing TLS", request: RouteRequest{Host: "vblog.ops.example.com", PathPrefix: "/", ServiceName: "vblog", ServicePort: 8081}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := policy.Validate(tt.request)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
		})
	}
}
