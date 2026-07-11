package rpc

import (
	"fmt"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/resolver"
	"google.golang.org/grpc/resolver/manual"
)

// RegisterHealth exposes the standard gRPC health service and marks the named services SERVING.
// Call SetServingStatus(NOT_SERVING) before graceful shutdown so clients stop sending new RPCs.
func RegisterHealth(server grpc.ServiceRegistrar, serviceNames ...string) (*health.Server, error) {
	if server == nil {
		return nil, fmt.Errorf("grpc service registrar is required")
	}
	healthServer := health.NewServer()
	healthgrpc.RegisterHealthServer(server, healthServer)
	healthServer.SetServingStatus("", healthgrpc.HealthCheckResponse_SERVING)
	for _, name := range serviceNames {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("grpc health service name is required")
		}
		healthServer.SetServingStatus(name, healthgrpc.HealthCheckResponse_SERVING)
	}
	return healthServer, nil
}

// NewStaticResolver is a deterministic teaching resolver for a known address set.
// Production resolvers update the same State from DNS, etcd, Kubernetes or another control plane.
func NewStaticResolver(scheme string, addresses []string) (*manual.Resolver, string, error) {
	scheme = strings.TrimSpace(scheme)
	if scheme == "" || strings.ContainsAny(scheme, ":/") {
		return nil, "", fmt.Errorf("invalid resolver scheme")
	}
	resolved := make([]resolver.Address, 0, len(addresses))
	for _, address := range addresses {
		address = strings.TrimSpace(address)
		if address == "" {
			return nil, "", fmt.Errorf("resolver address is required")
		}
		resolved = append(resolved, resolver.Address{Addr: address})
	}
	if len(resolved) == 0 {
		return nil, "", fmt.Errorf("at least one resolver address is required")
	}
	builder := manual.NewBuilderWithScheme(scheme)
	builder.InitialState(resolver.State{Addresses: resolved})
	return builder, scheme + ":///service", nil
}
