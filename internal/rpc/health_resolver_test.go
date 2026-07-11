package rpc

import (
	"context"
	"reflect"
	"testing"

	"google.golang.org/grpc"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/resolver"
)

func TestRegisterHealthTracksNamedService(t *testing.T) {
	server := grpc.NewServer()
	healthServer, err := RegisterHealth(server, "vblog.permission.v1.PermissionService")
	if err != nil {
		t.Fatal(err)
	}
	response, err := healthServer.Check(context.Background(), &healthgrpc.HealthCheckRequest{Service: "vblog.permission.v1.PermissionService"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != healthgrpc.HealthCheckResponse_SERVING {
		t.Fatalf("unexpected health status: %s", response.Status)
	}
	healthServer.SetServingStatus("vblog.permission.v1.PermissionService", healthgrpc.HealthCheckResponse_NOT_SERVING)
	response, err = healthServer.Check(context.Background(), &healthgrpc.HealthCheckRequest{Service: "vblog.permission.v1.PermissionService"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != healthgrpc.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("unexpected shutdown status: %s", response.Status)
	}
}

type recordingClientConn struct {
	resolver.ClientConn
	addresses []string
}

func (c *recordingClientConn) UpdateState(state resolver.State) error {
	c.addresses = c.addresses[:0]
	for _, address := range state.Addresses {
		c.addresses = append(c.addresses, address.Addr)
	}
	return nil
}

func TestNewStaticResolverPublishesCompleteAddressSet(t *testing.T) {
	builder, target, err := NewStaticResolver("vblog-static", []string{"10.0.0.11:18080", "10.0.0.12:18080"})
	if err != nil {
		t.Fatal(err)
	}
	clientConn := &recordingClientConn{}
	resolved, err := builder.Build(resolver.Target{}, clientConn, resolver.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer resolved.Close()
	if target != "vblog-static:///service" {
		t.Fatalf("unexpected target: %s", target)
	}
	want := []string{"10.0.0.11:18080", "10.0.0.12:18080"}
	if !reflect.DeepEqual(clientConn.addresses, want) {
		t.Fatalf("addresses=%v want=%v", clientConn.addresses, want)
	}
}

func TestNewStaticResolverRejectsEmptyAddressSet(t *testing.T) {
	if _, _, err := NewStaticResolver("vblog-static", nil); err == nil {
		t.Fatal("expected validation error")
	}
}
